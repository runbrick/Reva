package script

import (
	"errors"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/model"
)

func TestOfflineLibraries(t *testing.T) {
	for name, src := range map[string]string{
		"lodash":   "const _=require('lodash'); check(_.get({a:[42]},'a[0]')===42)",
		"uuid":     "const uuid=require('uuid'); check(uuid.validate(uuid.v4()) && uuid.validate(uuid()))",
		"dates":    "check(dayjs('2020-01-01').add(1,'day').format('DD')==='02');check(moment.duration(2,'days').asHours()===48)",
		"json5":    "check(JSON5.parse('{/* comment */key: 42,}').key===42)",
		"jsonpath": "check(jsonpath.query({x:[1,2]},'$.x[*]').join(',')==='1,2');check(jsonpath.value({x:[1,2]},'$.x[?(@>1)]')===2)",
		"xml":      "check(xml2Json('<root><x>abc</x></root>').root.x==='abc'); check(json2Xml({root:{x:'abc'}}).includes('<x>abc</x>'))",
		"chai":     "chai.expect([1,2]).to.have.members([2,1])",
		"crypto":   "check(CryptoJS.SHA512('abc').sigBytes===64);check(CryptoJS.lib.WordArray.random(8).sigBytes===8)",
		"rsa": `
        const rsa=new JSEncrypt({default_key_size:2048});
        check(rsa.decrypt(rsa.encrypt('hello'))==='hello');
        const sender=new JSEncrypt(), receiver=new JSEncrypt();
        sender.setPublicKey(rsa.getPublicKey());
        receiver.setPrivateKey(rsa.getPrivateKey());
        check(receiver.decrypt(sender.encrypt('你好'))==='你好');
        check(sender.decrypt("invalid")===false);
        check(sender.encrypt("x".repeat(256))===false);`,
		"sm": "check(sm.sm3('abc').length===64);const key='0123456789abcdeffedcba9876543210';check(sm.sm4.decrypt(sm.sm4.encrypt('abc',key),key)==='abc'); const kp=sm.sm2.generateKeyPairHex();check(sm.sm2.doDecrypt(sm.sm2.doEncrypt('abc',kp.publicKey),kp.privateKey)==='abc')",
		"node": `
        const assert=require('assert');
        assert.strictEqual(require('node:path').join('a','b'),'a/b');
        assert.strictEqual(require('util').format('%s','ok'),'ok');
        assert.strictEqual(require('url').parse('https://test/a').hostname,'test');
        assert.strictEqual(require('punycode').toASCII('abc'),'abc');
        assert.strictEqual(require('querystring').parse('x=1').x,'1');
        const d=new (require('string_decoder').StringDecoder)('utf8');
        check(d.write(Buffer.from('ok'))==='ok');
        const e=new (require('events').EventEmitter)();
        e.once('x',()=>console.log(1));
        check(e.emit('x'));
        const stream=new (require('stream').PassThrough)();
        stream.write(Buffer.from('ok'));
        check(stream.read().toString()==='ok');
        stream.end()`,
		"processors": "check(lower(substr(concat('A','B'),1))==='b');check(length('abc')===3);check(unbase64(base64('世界'))==='世界');check(md5('hello')==='5d41402abc4b2a76b9719d911017c592');check(decodeURIComponent(encodeURIComponent('/'))==='/')",
	} {
		t.Run(name, func(t *testing.T) {
			req := model.NewRequest("id")
			timeout := time.Duration(0)
			if name == "sm" {
				// SM2 key generation can exceed the default script budget on slower
				// CI runners. This test checks library wiring, not that budget.
				timeout = 10 * time.Second
			}
			out := RunPreWithOptions("function check(v){if(!v) throw Error('check failed')}\n"+src, &req, nil, timeout, RunOptions{})
			if out.Err != nil {
				t.Fatal(out.Err)
			}
		})
	}
}

func TestScopedTemplatesAndVault(t *testing.T) {
	req := model.NewRequest("id")
	scopes := &Scopes{}
	opts := RunOptions{Scopes: scopes}
	out := RunPreWithOptions(`
 for (const name of ['collectionVariables','environment','iterationData','variables']) {
   const scope=pm[name];
   scope.set("x",name);
   const template={a:["{{x}}",false,null,0,"{{unknown}}"]};
   pm.expect(scope.replaceIn(template).a).to.eql([name,false,null,0,"{{unknown}}"]);
   pm.expect(template.a[0]).to.equal("{{x}}");
   pm.expect(scope.replaceIn("{{$uuid}}").length).to.equal(36);
   pm.expect(scope.toObject().x).to.equal(name);
   scope.unset('x');
   pm.expect(scope.has('x')).to.equal(false);
 }
 pm.environment.set("x","e");pm.collectionVariables.set("x","c");pm.variables.set("x","l");
 pm.expect(pm.variables.replaceIn("{{x}}")).to.equal("l");
 pm.expect(pm.environment.replaceIn("{{x}}")).to.equal("e");
 pm.expect(pm.globals.replaceIn("{{x}}")).to.equal("c");
 pm.variables.unset("x");
 pm.expect(pm.variables.get("x")).to.equal("e");
 await pm.vault.set("key","temporary");
 `, &req, nil, 0, opts)
	if out.Err != nil {
		t.Fatal(out.Err)
	}
	result := RunTestsWithOptions(`
 pm.expect(await pm.vault.get("key")).to.equal("temporary");
 await pm.vault.unset("key");
 pm.expect(await pm.vault.get("key")).to.equal(undefined);
 pm.visualizer.set("<p>{{x}}</p>",{x:pm.collectionVariables.get("x")});
 `, req, testResponse(), nil, 0, opts)
	if result.Err != nil || scopes.Visualization != "c" {
		t.Fatalf("%v %q", result.Err, scopes.Visualization)
	}
}

func TestScriptTimers(t *testing.T) {
	req := model.NewRequest("id")
	out := RunPreWithOptions(`
 const timers=require('timers');
 const id=timers.setInterval(()=>{clearInterval(id);console.log("interval")},2);
 clearTimeout(setTimeout(()=>{throw Error('cancelled')},1));
 await new Promise(resolve=>setImmediate(resolve));
 console.log('resolved');
 `, &req, nil, 0, RunOptions{})
	if out.Err != nil || len(out.Logs) != 2 || out.Logs[0] != "resolved" {
		t.Fatalf("%+v", out)
	}
	out = RunPreWithOptions("setTimeout(()=>{},10000)", &req, nil, 50*time.Millisecond, RunOptions{})
	if !errors.Is(out.Err, ErrTimeout) {
		t.Fatal(out.Err)
	}
}

func TestSandboxModulesAndCompatibilityHelpers(t *testing.T) {
	req := model.NewRequest("request")
	req.URL = "https://example.test/{{id}}?q=1"
	req.Headers = []model.KV{{Key: "Cookie", Value: "session=abc"}}
	out := RunPreWithOptions(`
        postman.setEnvironmentVariable("id","123");
        pm.expect(pm.variables.replaceIn(pm.request.url)).to.equal("https://example.test/123?q=1");
        pm.expect(pm.request.url.query.toObject()).to.deep.equal({q:"1"});
        pm.expect(pm.cookies.get("session")).to.equal("abc");
        pm.expect(pm.cookies.has("constructor")).to.equal(false);
        pm.expect(pm.request.headers.count()).to.equal(1);
        pm.expect(pm.request.headers.map(x=>x.key)).to.have.members(["Cookie"]);
        pm.expect(pm.request.url.getHost()).to.equal("example.test");
        pm.expect(require("lodash")).to.equal(_);
        _.temporary=1;
        pm.expect(()=>require("fs")).to.throw();
        pm.expect(typeof process).to.equal("undefined");
        pm.test.skip("ignore",()=>{ throw Error("skipped"); });
        pm.test("async",done=>setTimeout(done,1));
        await pm.vault.set("token","only this send");
    `, &req, nil, 0, RunOptions{})
	if out.Err != nil || len(out.Results) != 1 || !out.Results[0].Passed {
		t.Fatalf("%+v", out)
	}
	next := RunTestsWithOptions(`
        pm.expect(_.temporary).to.equal(undefined);
        pm.expect(await pm.vault.get("token")).to.equal(undefined);
        pm.expect(responseCode.code).to.equal(200);
        pm.expect(JSON.parse(responseBody).token).to.equal("secret");
    `, req, testResponse(), nil, 0, RunOptions{})
	if next.Err != nil {
		t.Fatal(next.Err)
	}
}

func TestCryptoJSPassphraseFormats(t *testing.T) {
	req := model.NewRequest("formats")
	src := `
        const C=require("crypto-js");
        const pass="test passphrase";
        const enc=C.AES.encrypt("new format",pass).toString();
        pm.expect(enc).to.match(/^U2FsdGVkX1/);
        pm.expect(C.AES.decrypt(enc,pass).toString(C.enc.Utf8)).to.equal("new format");
        const iv=C.lib.WordArray.random(16);
        const legacy=C.AES.encrypt("old format",C.SHA256(pass),{iv}).ciphertext;
        const packed=iv.clone().concat(legacy).toString(C.enc.Base64);
        pm.expect(C.AES.decrypt(packed,pass).toString(C.enc.Utf8)).to.equal("old format");
    `
	if _, _, err := RunPre(src, &req, nil, 0); err != nil {
		t.Fatal(err)
	}
}
