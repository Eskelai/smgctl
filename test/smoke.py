#!/usr/bin/env python3
"""Exercise the compiled CLI and real HTTP traffic to two CPU mock engines.
Default: simulated gateway. --real: prestarted disposable SMG from compose.
"""
import argparse, json, os, pathlib, subprocess, tempfile, threading, time, urllib.request, urllib.error
from concurrent.futures import ThreadPoolExecutor
from mock_engine import serve as engine
from mock_gateway import serve as gateway

def request(base,path,data=None,token='test'):
    r=urllib.request.Request(base+path,None if data is None else json.dumps(data).encode(),{'Content-Type':'application/json','Authorization':'Bearer '+token});return json.load(urllib.request.urlopen(r,timeout=10))
def launch(s):threading.Thread(target=s.serve_forever,daemon=True).start();return 'http://127.0.0.1:'+str(s.server_port)

def stream(base, hold=False):
    body = {'model': 'mock-model', 'messages': [
        {'role': 'user', 'content': 'hold-stream' if hold else 'hello'}],
        'max_tokens': 2, 'stream': True}
    req = urllib.request.Request(base + '/v1/chat/completions', json.dumps(body).encode(),
                                 {'Content-Type': 'application/json', 'Authorization': 'Bearer test'})
    return urllib.request.urlopen(req, timeout=30)

def events(response):
    assert response.headers.get_content_type() == 'text/event-stream'
    for line in response:
        if line.startswith(b'data:'):
            data = line[5:].strip()
            if data == b'[DONE]':
                yield '[DONE]'
                return
            for choice in json.loads(data)['choices']:
                content = choice['delta'].get('content')
                if content:
                    yield content

def cordon_during_stream(base, direct_b, worker, cli, traffic):
    for _ in range(8):
        response = stream(base, hold=True)
        chunks = events(response)
        if next(chunks) == 'worker-b':
            break
        response.close()
    else:
        raise AssertionError('no streaming request reached worker B')

    with response, ThreadPoolExecutor(max_workers=1) as pool:
        cordon = pool.submit(cli, 'cordon', worker['url'])
        try:
            deadline = time.monotonic() + 10
            while True:
                workers = request(base, '/workers')['workers']
                live = next((w for w in workers if w['id'] == worker['id']), None)
                assert live is not None, 'worker disappeared before drain could be observed'
                if live['status'] == 'draining':
                    break
                if cordon.done():
                    cordon.result()
                assert time.monotonic() < deadline, 'worker did not enter drain'
                time.sleep(.05)
            assert traffic(4) == {'worker-a'}
            with stream(base) as fresh:
                assert list(events(fresh)) == ['worker-a', ' done', '[DONE]']
        finally:
            request(direct_b, '/test/release-stream', {})
        assert list(chunks) == [' done', '[DONE]']
        cordon.result()
    print('PASS in-flight SSE completes and new traffic routes away during cordon', flush=True)

def main():
    p=argparse.ArgumentParser();p.add_argument('--binary',default='./smgctl');p.add_argument('--real',action='store_true');p.add_argument('--skip-tui',action='store_true');a=p.parse_args();binary=str(pathlib.Path(a.binary).resolve())
    with tempfile.TemporaryDirectory() as d:
        env=dict(os.environ,SMGCTL_CONFIG=d+'/config.json',SMG_TOKEN='test',TERM='xterm-256color');state=d+'/state'; token='test'
        if a.real:base=os.getenv('SMG_TEST_URL','http://127.0.0.1:33000');addrA='http://mock-a:8000';addrB='http://mock-b:8000';directB=os.getenv('SMG_TEST_ENGINE_B','http://127.0.0.1:38002');deadline=time.time()+180
        else:sim=gateway();base=launch(sim);addrA=launch(engine(0,'worker-a'));addrB=launch(engine(0,'worker-b'));directB=addrB;deadline=time.time()+5
        def cli(*args,ok=True):
            r=subprocess.run([binary,'--state-dir',state,'--timeout','120s',*args],env=env,capture_output=True,text=True,timeout=130);assert (r.returncode==0)==ok,(args,r.returncode,r.stdout,r.stderr);return r.stdout
        def rows():return json.loads(cli('get','workers','-o','json'))['items']
        def traffic(n):return {request(base,'/v1/chat/completions',{'model':'mock-model','messages':[{'role':'user','content':'hello'}],'max_tokens':2})['choices'][0]['message']['content'] for _ in range(n)}
        def spec(address,priority):return {'url':address,'worker_type':'regular','runtime_type':'sglang','connection_mode':'http','models':[{'id':'mock-model'}],'priority':priority,'health':{'drain_settle_secs':3 if a.real else 1}}
        def putfile(name,obj):path=d+'/'+name;pathlib.Path(path).write_text(json.dumps(obj));return path
        while True:
            try:request(base,'/workers');break
            except Exception:
                if time.time()>deadline:raise
                time.sleep(1)
        cli('config','set-context','test','--server',base,'--token-env','SMG_TOKEN');cli('config','set-context','other','--server','http://127.0.0.1:1');cli('config','use-context','test');assert cli('config','current-context').strip()=='test'
        print('PASS contexts and configuration',flush=True)
        sa,sb=spec(addrA,40),spec(addrB,75)
        if not a.real:cli('create','-f',putfile('a.json',sa))
        else:
            while not any(w.get('url')==addrA and w.get('status')=='ready' for w in rows()):
                if time.time()>deadline:raise RuntimeError('startup worker did not become ready')
                time.sleep(1)
            discovery = os.getenv('SMG_TEST_DISCOVERY', 'http://127.0.0.1:33001')
            while True:
                try:
                    discovered = request(discovery, '/workers?origin=discovery')['workers']
                    if any(w['url'] == addrA and w['status'] == 'ready' for w in discovered):
                        break
                except OSError:
                    if time.time() > deadline:
                        raise
                if time.time() > deadline:
                    raise RuntimeError('file-discovered worker did not become ready')
                time.sleep(1)
            assert request(discovery, '/workers?origin=local')['workers'] == []
            spec_a = putfile('a.json', sa)
            cli('--server', discovery, 'inventory', 'import', '-f', spec_a, ok=False)
            cli('--server', discovery, 'cordon', addrA, '--spec', spec_a, ok=False)
            cli('--server', discovery, 'delete', 'worker', addrA, '--yes', ok=False)
            assert request(discovery, '/workers?origin=discovery')['workers'][0]['id'] == discovered[0]['id']
            print('PASS file discovery ownership blocks inventory import, cordon and deletion', flush=True)
        worker_b = d + '/b.yaml'
        pathlib.Path(worker_b).write_text('\n'.join(f'{key}: {json.dumps(value)}' for key, value in sb.items()))
        cli('create','-f',worker_b);before=next(w for w in rows() if w['url']==addrB);assert len(rows())==2;assert traffic(8)=={'worker-a','worker-b'}
        assert 'items:' in cli('get', 'workers', '-o', 'yaml')
        print('PASS registration and both upstream HTTP responses',flush=True)
        cli('patch','worker',addrB,'-f',putfile('patch.json',{'priority':80}));assert next(w for w in rows() if w['url']==addrB)['priority']==80
        if a.real:
            detail = request(base, '/workers/' + before['id'])
            assert detail['url'] == addrB and detail['priority'] == 80
            assert detail['worker_type'] == 'regular' and detail['connection_mode'] == 'http'
            assert detail['runtime_type'] == 'sglang' and detail['status'] == 'ready'
            assert detail['health']['drain_settle_secs'] == 3
            assert detail['models'][0]['id'] == 'mock-model' and 'job_status' not in detail
            assert {w['url'] for w in request(base, '/workers?origin=local')['workers']} == {addrA, addrB}
            assert request(base, '/workers?origin=discovery')['workers'] == []
            print('PASS actual worker list, detail, models, health and origin schemas', flush=True)
            cordon_during_stream(base, directB, before, cli, traffic)
        else:
            cli('cordon',addrB)
        paused=next(w for w in rows() if w['url']==addrB);assert paused['local_phase']=='Paused';assert traffic(8)=={'worker-a'};assert request(directB,'/health')['status']=='ok';assert len(request(base,'/workers')['workers'])==1
        print('PASS patch, persistent cordon, exclusion from new traffic, engine remains running',flush=True)
        cli('uncordon',addrB);after=next(w for w in rows() if w['url']==addrB);assert after['id']!=before['id'];assert after['priority']==80;assert traffic(8)=={'worker-a','worker-b'}
        print('PASS resume with preserved priority and new UUID, both route again',flush=True)
        if not a.real:
            assert '20.0%' in cli('get','loads');assert 'mock-model' in cli('get','models')
            sim.delete_delay=1.5
            killed=subprocess.Popen([binary,'--state-dir',state,'cordon',addrB],env=env,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
            deadline=time.time()+5
            try:
                while not any(w['url']==addrB and w['status']=='draining' for w in request(base,'/workers')['workers']):
                    if time.time()>deadline:raise RuntimeError('no draining state')
                    time.sleep(.025)
                killed.kill();killed.wait(timeout=5)
                assert any(w.get('local_phase')=='Cordoning' for w in rows())
                cli('uncordon',addrB,ok=False)
                time.sleep(1.6);cli('reconcile',addrB);assert any(w.get('local_phase')=='Paused' for w in rows());cli('uncordon',addrB)
                print('PASS SIGKILL during deregistration, kernel lock release, journal reconciliation and resume',flush=True)
            finally:
                if killed.poll() is None:killed.kill();killed.wait()
                sim.delete_delay=.15
        cli('--read-only','cordon',addrB,ok=False);cli('delete','worker',addrB,ok=False)
        print('PASS read-only and destructive confirmation',flush=True)
        if not a.skip_tui:
            import pty, select, fcntl, signal, termios, struct
            master,slave=pty.openpty();fcntl.ioctl(slave,termios.TIOCSWINSZ,struct.pack('HHHH',24,80,0,0));original=termios.tcgetattr(slave);proc=subprocess.Popen([binary,'--state-dir',state,'--interval','250ms','tui'],stdin=slave,stdout=slave,stderr=slave,env=env);buf=b''
            def wait_for(needle):
                nonlocal buf
                end=time.time()+12
                while needle not in buf:
                    if time.time()>end:raise AssertionError((needle,buf[-3000:]))
                    if select.select([master],[],[],.1)[0]:buf+=os.read(master,65536)
                buf=buf.split(needle, 1)[1]
            try:
                wait_for(b'workers(test)[2]')
                wait_for(b'MODEL')
                fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack('HHHH', 45, 160, 0, 0))
                proc.send_signal(signal.SIGWINCH)
                wait_for(b'RANKS')
                wait_for(b'URL')
                fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack('HHHH', 24, 80, 0, 0))
                proc.send_signal(signal.SIGWINCH)
                wait_for(b'MODEL')
                os.write(master, b'2')
                wait_for(b'loads(test)')
                os.write(master, b'\t')
                wait_for(b'models(test)')
                os.write(master, b'\x1b[Z')
                wait_for(b'loads(test)')
                os.write(master, b'1')
                wait_for(b'workers(test)[2]')
                os.write(master, b'e');wait_for(b'Ctrl+S review')
                os.write(master, b'\x13');wait_for(b'Confirm patch')
                os.write(master, b'n')
                if not a.real:
                    time.sleep(.15)
                    os.write(master,b'c');wait_for(b'Confirm cordon');os.write(master,b'y');wait_for(b'cordon completed')
                    assert any(w.get('local_phase') == 'Paused' for w in rows())
                    os.write(master,b':paused\r');wait_for(b'paused(test)[1]')
                    os.write(master,b'u');wait_for(b'Confirm uncordon');os.write(master,b'y');wait_for(b'uncordon completed')
                os.write(master,b':loads\r');wait_for(b'loads(test)');os.write(master,b':workers\r');wait_for(b'workers(test)[2]');os.write(master,b':ctx\r');wait_for(b'ctx(test)[2]');os.write(master,b':workers\r');wait_for(b'workers(test)[2]');os.write(master,b'?');wait_for(b'SMGCTL HELP');os.write(master,b'\x1b');time.sleep(.15);os.write(master,b'q');assert proc.wait(timeout=5)==0;assert termios.tcgetattr(slave)==original
            finally:
                if proc.poll() is None:proc.kill();proc.wait()
                os.close(master);os.close(slave)
            print('PASS actual PTY navigation, help, terminal restoration (simulated mode also tests cordon/resume keys)',flush=True)
        cli('delete','worker',addrB,'--yes');assert len(rows())==1;print('PASS permanent deletion',flush=True)
        print('REAL SMG smoke passed' if a.real else 'SIMULATED GATEWAY smoke passed (not actual SMG)',flush=True)
if __name__=='__main__':main()
