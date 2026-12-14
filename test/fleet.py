"""End-to-end checks for two independent registries behind Bearer proxies."""
import argparse
import json
import os
import pathlib
import subprocess
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

ADDRESS = "http://proxy/w1"
KEY = "fake-worker-credential"


class Member(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def reply(self, body, status=200):
        self.send_response(status)
        self.send_header("X-Upstream", self.server.member)
        self.end_headers()
        self.wfile.write(json.dumps(body).encode())

    def do_GET(self):
        if self.headers.get("Authorization") != "Bearer gateway":
            return self.reply({}, 401)
        if self.path == "/loads":
            return self.reply({"loads": [{"worker": ADDRESS, "dp_rank": 0}]})
        if self.path == "/v1/models":
            return self.reply({"data": [{"id": "test"}]})
        if self.path.split("?")[0] == "/workers":
            return self.reply({"workers": list(self.server.registry.values())})
        worker = self.server.registry.get(self.path.removeprefix("/workers/"))
        if worker is None:
            return self.reply({}, 404)
        self.reply(worker)

    def do_DELETE(self):
        if self.headers.get("Authorization") != "Bearer gateway":
            return self.reply({}, 401)
        if self.server.fail_delete:
            return self.reply({}, 503)
        self.server.registry.pop(self.path.removeprefix("/workers/"))
        self.reply({})

    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        if self.headers.get("Authorization") != "Bearer gateway" or body.pop("api_key", "") != KEY:
            return self.reply({}, 401)
        worker_id = self.server.member + "-new"
        body.update(id=worker_id, status="ready", worker_type="regular")
        if self.server.metadata:
            body["labels"] = {"engine": "sglang"}
        self.server.registry[worker_id] = body
        self.reply({"worker_id": worker_id}, 202)


def start(member):
    server = ThreadingHTTPServer(("127.0.0.1", 0), Member)
    server.member = member
    server.fail_delete = False
    server.metadata = True
    server.registry = {
        member: dict(id=member, url=ADDRESS, status="ready", worker_type="regular",
                     labels={"engine": "sglang"})
    }
    threading.Thread(target=server.serve_forever, daemon=True).start()
    return server


def exercise(binary, root, servers):
    env = dict(os.environ, SMGCTL_CONFIG=str(root / "config"), FLEET_TOKEN="gateway")
    env.pop("ENGINE_KEY", None)
    command = [binary, "--state-dir", str(root / "state")]

    def cli(*args, ok=True):
        result = subprocess.run(command + list(args), env=env, capture_output=True,
                                text=True, timeout=15)
        assert (result.returncode == 0) == ok, (args, result.stderr)
        assert KEY not in result.stdout + result.stderr
        return result

    for server in servers:
        args = ["config", "set-context", server.member, "--server",
                f"http://127.0.0.1:{server.server_port}", "--token-env", "FLEET_TOKEN"]
        cli(*args)
        assert "401" in cli("--context", server.member, "get", "models", ok=False).stderr
        cli(*args, "--auth-scope", "all")
        assert "Upstream: " + server.member in cli("--context", server.member, "get", "loads").stderr

    a, b = servers
    a.registry["pd"] = dict(id="pd", url="http://proxy/w2", status="ready",
                            worker_type="regular", engine_load={"dp_rank_count": 8,
                            "loads": [{"worker_type": "prefill", "dp_rank": i} for i in range(8)]})
    assert "PD-disaggregated" in cli("delete", "worker", "w2", "--yes", ok=False).stderr
    cli("config", "set-context", "fleet", "--members", "a,b")
    cli("config", "use-context", "fleet")
    data = json.loads(cli("get", "workers", "-o", "json").stdout)["items"]
    assert data[0]["members"]["b"]["id"] == "b"
    assert data[1]["members"]["b"] is None and data[1]["worker_type"] == "prefill"
    assert "proxy/w1" in cli("get", "workers").stdout
    assert len(json.loads(cli("get", "models").stdout)["data"]) == 2
    assert "b@b/" in cli("get", "loads").stdout
    watch = subprocess.Popen(command + ["get", "workers", "--watch", "--interval", "100ms"],
                             env=env, stdout=subprocess.PIPE, text=True)
    try:
        try:
            watch.communicate(timeout=1)
            raise AssertionError("watch exited early")
        except subprocess.TimeoutExpired:
            watch.terminate()
            output, _ = watch.communicate(timeout=5)
            assert output.count("proxy/w1") >= 2
    finally:
        if watch.poll() is None:
            watch.kill()
            watch.wait()

    spec = root / "worker.json"
    spec.write_text(json.dumps({"url": ADDRESS, "worker_type": "regular"}))
    pause = ["cordon", "w1", "--spec", str(spec), "--api-key-env", "ENGINE_KEY"]
    b.registry["b"]["url"] = "http://other/w1"
    cli(*pause, ok=False)
    assert "a" in a.registry
    b.registry["b"]["url"] = ADDRESS
    cli(*pause)
    assert "a" not in a.registry and not b.registry
    assert "ENGINE_KEY" in cli("uncordon", "w1", ok=False).stderr
    env["ENGINE_KEY"] = KEY
    b.metadata = False
    result = cli("uncordon", "w1")
    assert "WARNING" in result.stderr and "b: completed" in result.stderr
    assert "a-new" in a.registry and "b-new" in b.registry
    for file in root.rglob("*"):
        if file.is_file():
            assert KEY.encode() not in file.read_bytes()
    b.fail_delete = True
    assert "a: completed" in cli(*pause, ok=False).stderr
    assert "a-new" not in a.registry and "b-new" in b.registry
    print("PASS proxy auth, mesh reads, watch, PD guard, credential restore and partial failure")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--binary", required=True)
    args = parser.parse_args()
    servers = [start("a"), start("b")]
    try:
        with tempfile.TemporaryDirectory() as directory:
            exercise(args.binary, pathlib.Path(directory), servers)
    finally:
        for server in servers:
            server.shutdown()
            server.server_close()
