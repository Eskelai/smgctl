#!/usr/bin/env python3
"""Launch an isolated simulated SMG and real interactive smgctl session."""
import argparse, json, os, pathlib, subprocess, tempfile, threading
from mock_engine import serve as engine
from mock_gateway import serve as gateway

def start(s):
    threading.Thread(target=s.serve_forever,daemon=True).start();return 'http://127.0.0.1:'+str(s.server_port)
if __name__=='__main__':
    p=argparse.ArgumentParser();p.add_argument('--binary',default='./smgctl');a=p.parse_args();binary=str(pathlib.Path(a.binary).resolve())
    with tempfile.TemporaryDirectory() as d:
        base=start(gateway());env=dict(os.environ,SMGCTL_CONFIG=d+'/config.json',SMG_TOKEN='test');cmd=[binary,'--server',base,'--state-dir',d+'/state']
        for index in range(1, 6):
            n = f'worker-{index:02d}'
            # Worker URLs use distinct loopback ports; names are labels for this simulator.
            url=start(engine(0,n));spec={'url':url,'worker_type':'regular','runtime_type':'sglang','models':[{'id':'mock-model'}],'labels':{'name':n},'priority':50};path=pathlib.Path(d)/(n+'.json');path.write_text(json.dumps(spec));subprocess.run(cmd+['create','-f',str(path)],env=env,check=True,stdout=subprocess.DEVNULL)
        print('Isolated simulated gateway. No production connections. Press ? for help.')
        subprocess.run(cmd+['tui'],env=env,check=True)
