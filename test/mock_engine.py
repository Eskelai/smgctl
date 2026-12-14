#!/usr/bin/env python3
"""CPU-only OpenAI/SGLang-shaped mock. No actual tokenization or GPU."""
import argparse, json, threading, time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

class Engine(BaseHTTPRequestHandler):
    def log_message(self,*args): pass
    def reply(self,data,status=200):
        raw=json.dumps(data).encode(); self.send_response(status);self.send_header('Content-Type','application/json');self.send_header('Content-Length',str(len(raw)));self.end_headers();self.wfile.write(raw)
    def do_GET(self):
        p=self.path.split('?')[0]
        if p in ('/health','/health_generate','/ready','/healthz'): self.reply({'status':'ok'})
        elif p=='/v1/models':self.reply({'object':'list','data':[{'id':'mock-model','object':'model','owned_by':'mock','created':0}]})
        elif p in ('/get_model_info','/model_info','/get_server_info','/server_info'):
            self.reply({'model_path':'mock-model','served_model_name':'mock-model','tokenizer_path':'mock-model','is_generation':True,'context_length':4096,'max_total_num_tokens':10000,'max_running_requests':32,'tp_size':1,'dp_size':1,'version':'0.5.21','runtime_type':'sglang','architectures':['LlamaForCausalLM']})
        elif p in ('/v1/loads','/loads','/get_loads','/get_load'):
            self.reply({'timestamp':'2026-01-01T00:00:00Z','dp_rank_count':1,'loads':[{'dp_rank':0,'num_running_reqs':2,'num_waiting_reqs':1,'num_total_reqs':3,'num_used_tokens':2000,'max_total_num_tokens':10000,'token_usage':.2,'gen_throughput':123.0,'cache_hit_rate':.5,'max_running_requests':32}]})
        elif p=='/metrics':
            raw=b'sglang:num_running_reqs 2\nsglang:num_queue_reqs 1\nsglang:token_usage 0.2\n';self.send_response(200);self.send_header('Content-Type','text/plain');self.send_header('Content-Length',str(len(raw)));self.end_headers();self.wfile.write(raw)
        else:self.reply({'error':'unknown path'},404)
    def do_POST(self):
        p=self.path.split('?')[0]
        raw=self.rfile.read(int(self.headers.get('Content-Length','0')));d=json.loads(raw or b'{}')
        if p=='/test/release-stream':
            self.server.stream_release.set()
            self.reply({'status':'released'})
            return
        if p=='/flush_cache':self.reply({'status':'success'});return
        if p not in ('/v1/chat/completions','/v1/completions'):self.reply({'error':'unknown path'},404);return
        content=self.server.identity
        if d.get('stream'):
            hold = content == 'worker-b' and d['messages'][0]['content'] == 'hold-stream'
            if hold:
                self.server.stream_release.clear()
            self.send_response(200);self.send_header('Content-Type','text/event-stream');self.end_headers()
            for i,chunk in enumerate([content,' done']):
                x={'id':'mock','object':'chat.completion.chunk','created':0,'model':'mock-model','choices':[{'index':0,'delta':{'content':chunk},'finish_reason':None}]}; self.wfile.write(('data: '+json.dumps(x)+'\n\n').encode()); self.wfile.flush();time.sleep(.4)
                if i == 0 and hold:
                    if not self.server.stream_release.wait(30):
                        return
            self.wfile.write(b'data: [DONE]\n\n');return
        self.reply({'id':'mock','object':'chat.completion','created':0,'model':'mock-model','choices':[{'index':0,'message':{'role':'assistant','content':content},'finish_reason':'stop'}],'usage':{'prompt_tokens':1,'completion_tokens':1,'total_tokens':2}})

def serve(port,identity,host='127.0.0.1'):
    s=ThreadingHTTPServer((host,port),Engine)
    s.identity=identity
    s.stream_release=threading.Event()
    return s
if __name__=='__main__':
    p=argparse.ArgumentParser();p.add_argument('--port',type=int,default=8000);p.add_argument('--name',default='worker-a');p.add_argument('--host',default='0.0.0.0');a=p.parse_args();serve(a.port,a.name,a.host).serve_forever()
