import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
const base = process.env.API_URL || 'http://127.0.0.1:5173/api/v1';
const story = { start: { title: '开场', lines: ['测试剧情'], choices: [{text:'继续',next:'end',effect:{skill:1}}], shots:[] }, end:{title:'结局',lines:['结束'],ending:'done',shots:[]} };
// request checks both the HTTP status and JSON contract for each live API operation.
async function request(method,path,body,status=200,key){
 const response=await fetch(base+path,{method,headers:{'Content-Type':'application/json',...(key?{'Idempotency-Key':key}:{})},body:body===undefined?undefined:JSON.stringify(body)});
 const envelope=await response.json();assert.equal(response.status,status,JSON.stringify(envelope));assert.equal(envelope.code,status);assert.ok(envelope.data && !Array.isArray(envelope.data));return envelope.data;
}
// finish polls a durable job until the worker reports a terminal result.
async function finish(pid,id){for(let i=0;i<480;i++){const {job}=await request('GET',`/projects/${pid}/jobs/${id}`);if(job.status==='succeeded')return job;if(job.status==='failed')throw Error(job.error);await new Promise(resolve=>setTimeout(resolve,250));}throw Error('Worker timeout')}
let id;
try{
 assert.equal((await request('GET','/health')).ready,true);
 const key=randomUUID(),body={title:'接口联调临时作品',theme:'integration',style:'comic',mode:'draft',story,positions:{start:{x:0,y:0}}};
 const {project:p}=await request('POST','/projects',body,200,key);id=p.id;
 assert.equal((await request('POST','/projects',body,200,key)).project.id,id);
 await request('POST','/projects',{...body,title:'不同请求'},400,key);
 assert.ok(p.story.start.choices[0].id);
 const laid=(await request('PUT',`/projects/${id}/layout`,{baseLayoutVersion:p.layoutVersion,positions:{start:{x:99,y:88}}})).project;
 assert.equal(laid.revisionId,p.revisionId);assert.equal(laid.layoutVersion,p.layoutVersion+1);
 const ckey=randomUUID();const change={baseRevisionId:p.revisionId,title:'已修改',story:p.story};
 const changed=(await request('POST',`/projects/${id}/changes`,change,200,ckey)).project;
 assert.notEqual(changed.revisionId,p.revisionId);assert.equal(changed.positions.start.x,99);
 const conflict=await request('POST',`/projects/${id}/changes`,change,400,randomUUID());assert.equal(conflict.reason,'revision_conflict');
 assert.equal((await request('POST',`/projects/${id}/changes`,change,200,ckey)).project.revisionId,changed.revisionId);
 await request('PUT',`/projects/${id}/layout`,{baseLayoutVersion:p.layoutVersion,positions:{}},400);
 assert.equal((await request('GET',`/projects/${id}/revisions/${p.revisionId}`)).project.title,body.title);
 const report=await request('POST',`/projects/${id}/validations`,{});assert.equal(report.validation.valid,true);
 const {conversation}=await request('POST',`/projects/${id}/conversations`,{});
 const messageKey=randomUUID(),msg={content:'请帮我梳理故事',context:{nodeId:'start'}};
 const sent=await request('POST',`/projects/${id}/conversations/${conversation.id}/messages`,msg,200,messageKey);
 assert.equal((await request('POST',`/projects/${id}/conversations/${conversation.id}/messages`,msg,200,messageKey)).runId,sent.runId);
 await finish(id,sent.runId);
 const {items}=await request('GET',`/projects/${id}/conversations/${conversation.id}/messages`);assert.equal(items.length,2);assert.equal(items[1].role,'assistant');assert.ok(items[1].content.trim());
 const {runId}=await request('POST',`/projects/${id}/generation-runs`,{mode:'validate',inputRevisionId:changed.revisionId},200,randomUUID());
 const validated=await finish(id,runId);assert.equal(validated.result.validation.valid,true);
 assert.equal((await request('GET',`/projects/${id}`)).project.revisionId,changed.revisionId);
 await request('POST',`/projects/${id}/generation-runs`,{mode:'real_video'},400);
 const second=(await request('POST','/projects',{...body,title:'隔离项目'},200,randomUUID())).project;
 try{await request('GET',`/projects/${second.id}/conversations/${conversation.id}/messages`,undefined,404);await request('GET',`/projects/${second.id}/jobs/${sent.runId}`,undefined,404);}finally{await request('DELETE',`/projects/${second.id}`)}
 const events=await request('GET',`/projects/${id}/events?after=0&limit=2`);assert.equal(events.items.length,2);assert.equal(events.hasMore,true);
 await request('GET',`/projects/${id}/events?after=bad`,undefined,400);
 console.log('PASS: live API/proxy, project persistence, content/layout CAS, idempotency, history, validation, durable Agent chat, ownership and event pagination');
}finally{if(id){await request('DELETE',`/projects/${id}`);await request('GET',`/projects/${id}`,undefined,404)}}
