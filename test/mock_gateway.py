"""Explicitly simulated SMG management API + round-robin HTTP data plane."""
import json, threading, uuid, urllib.request, time
from http.server import ThreadingHTTPServer, BaseHTTPRequestHandler
class Gateway(BaseHTTPRequestHandler):
    def log_message(self,*args):pass
    def reply(self,data,status=200):
        raw=json.dumps(data).encode();self.send_response(status);self.send_header('Content-Type','application/json');self.send_header('Content-Length',str(len(raw)));self.end_headers();self.wfile.write(raw)
    def request(self):
        p=self.path.split('?')[0];m=self.command;s=self.server; data=json.loads(self.rfile.read(int(self.headers.get('Content-Length','0'))) or b'{}')
        if p.startswith('/workers') and self.headers.get('Authorization')!='Bearer test':self.reply({'error':'unauthorized'},401);return
        if p=='/health':self.reply({'status':'ok'});return
        if p=='/v1/models':self.reply({'data':[{'id':'mock-model'}]});return
        if p=='/v1/chat/completions' and m=='POST':
            with s.lock:
                live=[w['url'] for w in s.workers.values() if w['status']=='ready']
                if not live:self.reply({'error':'no ready workers'},503);return
                address=live[s.rr%len(live)];s.rr+=1
            req=urllib.request.Request(address+p,json.dumps(data).encode(),{'Content-Type':'application/json'});resp=urllib.request.urlopen(req,timeout=5);self.reply(json.load(resp));return
        with s.lock:
            now=time.monotonic()
            for k,w in list(s.workers.items()):
                if k in s.jobs and s.jobs[k][0]<=now:
                    _,action,spec=s.jobs.pop(k)
                    if action=='delete':del s.workers[k];continue
                    w.update(spec);w['status']='ready';w.pop('job_status',None)
            if p=='/workers' and m=='GET': self.reply({'workers':[w for w in s.workers.values() if w['status']!='pending']});return
            if p=='/loads':self.reply({'timestamp':'2026-01-01T00:00:00Z','version':'simulated-smg-1.15.0','loads':[{'worker':w['url'],'dp_rank':0,'num_running_reqs':2,'num_waiting_reqs':1,'token_usage':.2} for w in s.workers.values() if w['status']=='ready']});return
            if p=='/workers' and m=='POST':
                k=str(uuid.uuid4());s.workers[k]={'id':k,'url':data['url'],'status':'pending','job_status':{'status':'processing'},'worker_type':'regular'};s.jobs[k]=(now+.12,'add',data);self.reply({'worker_id':k,'status':'accepted'},202);return
            if p.startswith('/workers/'):
                k=p.rsplit('/',1)[1];w=s.workers.get(k)
                if w is None:self.reply({'error':'missing'},404);return
                if m=='GET':self.reply(w);return
                if m=='DELETE':w['status']='draining';w['job_status']={'status':'processing'};s.jobs[k]=(now+s.delete_delay,'delete',{});self.reply({'worker_id':k},202);return
                if m in ('PATCH','PUT'):
                    w['job_status']={'status':'processing'};s.jobs[k]=(now+.12,'edit',data);self.reply({'worker_id':k},202);return
            if p=='/flush_cache':self.reply({'status':'success'});return
        self.reply({'error':'missing'},404)
    do_GET=do_POST=do_PATCH=do_PUT=do_DELETE=request

def serve(port=0):
    s=ThreadingHTTPServer(('127.0.0.1',port),Gateway);s.workers={};s.jobs={};s.lock=threading.Lock();s.rr=0;s.delete_delay=.15;return s
