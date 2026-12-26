package gui

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

func shellLiteral(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }

func (r *codeRequest) curl(sep string) string {
	parts := []string{"curl -X " + shellLiteral(r.method)}
	for _, h := range r.headers {
		value := h.Key + ": " + h.Value
		if h.Value == "" {
			value = h.Key + ";"
		}
		parts = append(parts, "-H "+shellLiteral(value))
	}
	parts = append(parts, shellLiteral(r.address))
	for _, d := range r.data {
		parts = append(parts, d.Key+" "+shellLiteral(d.Value))
	}
	return strings.Join(parts, sep)
}

const lineContinuation = " \\\n  "

var codeTargets = []string{
	"Shell (cURL)", "Shell (HTTPie)", "Shell (wget)", "C# (HttpClient)", "Go (net/http)", "HTTP (1.1)",
	"Java (HttpClient)", "JavaScript (Axios)", "JavaScript (Fetch)", "JavaScript (jQuery)", "JavaScript (XHR)",
	"Kotlin (OkHttp)", "Node.js (Axios)", "Node.js (Fetch)", "Python (requests)", "Python (httpx)", "PHP (cURL)",
}

func (r *codeRequest) targets() []string {
	// A file path or multipart field must never become a literal request body.
	if len(r.data) > 0 && r.data[0].Key != "--data-raw" {
		return codeTargets[:1]
	}
	targets := make([]string, 0, len(codeTargets))
	for _, name := range codeTargets {
		if len(r.data) > 0 && (r.method == "GET" || r.method == "HEAD") && (strings.Contains(name, "Fetch") || strings.HasPrefix(name, "JavaScript") || name == "Kotlin (OkHttp)") {
			continue
		}
		if name == "HTTP (1.1)" {
			u, err := url.Parse(r.address)
			if err != nil || u.Host == "" {
				continue
			}
		}
		targets = append(targets, name)
	}
	return targets
}

func codeLiteral(value string) string {
	b, _ := json.Marshal(value)
	return string(b)
}

func (r *codeRequest) render(target string) string {
	if target == "Shell (cURL)" {
		return r.curl(lineContinuation)
	}
	var b strings.Builder
	write := func(f string, args ...any) { fmt.Fprintf(&b, f, args...) }
	method, address := codeLiteral(r.method), codeLiteral(r.address)
	hasBody := len(r.data) > 0
	body := ""
	if hasBody {
		body = r.data[0].Value
	}
	quoted := codeLiteral(body)
	headers := make(map[string]string)
	for _, h := range r.headers {
		if old, ok := headers[h.Key]; ok {
			headers[h.Key] = old + ", " + h.Value
		} else {
			headers[h.Key] = h.Value
		}
	}
	object := "{}"
	if len(headers) > 0 {
		data, _ := json.MarshalIndent(headers, "  ", "  ")
		object = string(data)
	}
	switch target {
	case "Shell (HTTPie)", "Shell (wget)":
		if target == "Shell (wget)" {
			write("wget -O - --method=%s", shellLiteral(r.method))
			for _, h := range r.headers {
				write("%s--header=%s", lineContinuation, shellLiteral(h.Key+": "+h.Value))
			}
			if hasBody {
				write("%s--body-data=%s", lineContinuation, shellLiteral(body))
			}
			write("%s-- %s", lineContinuation, shellLiteral(r.address))
		} else {
			write("http --ignore-stdin")
			if hasBody {
				write(" --raw=%s", shellLiteral(body))
			}
			write(" %s %s", shellLiteral(r.method), shellLiteral(r.address))
			for _, h := range r.headers {
				write("%s%s", lineContinuation, shellLiteral(h.Key+":"+h.Value))
			}
		}
	case "HTTP (1.1)":
		u, _ := url.Parse(r.address)
		write("%s %s HTTP/1.1\r\n", r.method, u.RequestURI())
		if _, ok := headers["Host"]; !ok {
			write("Host: %s\r\n", u.Host)
		}
		for _, h := range r.headers {
			write("%s: %s\r\n", h.Key, h.Value)
		}
		if hasBody && headers["Content-Length"] == "" && headers["Transfer-Encoding"] == "" {
			write("Content-Length: %d\r\n", len(body))
		}
		write("\r\n%s", body)
	case "C# (HttpClient)":
		write("using System;\nusing System.Net.Http;\nusing System.Text;\n\nusing var client = new HttpClient();\nusing var request = new HttpRequestMessage(new HttpMethod(%s), %s);\n", method, address)
		if hasBody {
			write("request.Content = new ByteArrayContent(Encoding.UTF8.GetBytes(%s));\n", quoted)
		}
		for _, h := range r.headers {
			if strings.HasPrefix(h.Key, "Content-") {
				if !hasBody {
					write("request.Content ??= new ByteArrayContent(Array.Empty<byte>());\n")
				}
				write("request.Content.Headers.TryAddWithoutValidation(%s, %s);\n", codeLiteral(h.Key), codeLiteral(h.Value))
			} else {
				write("request.Headers.TryAddWithoutValidation(%s, %s);\n", codeLiteral(h.Key), codeLiteral(h.Value))
			}
		}
		write("using var response = await client.SendAsync(request);\nConsole.WriteLine(await response.Content.ReadAsStringAsync());")
	case "Kotlin (OkHttp)":
		kotlin := func(s string) string { return strings.ReplaceAll(codeLiteral(s), "$", "\\$") }
		payload := "null"
		if hasBody || r.method == "POST" || r.method == "PUT" || r.method == "PATCH" {
			payload = kotlin(body) + ".toRequestBody(null)"
		}
		write("import okhttp3.*\nimport okhttp3.RequestBody.Companion.toRequestBody\n\nfun main() {\n    val request = Request.Builder()\n        .url(%s)\n", kotlin(r.address))
		for _, h := range r.headers {
			write("        .addHeader(%s, %s)\n", kotlin(h.Key), kotlin(h.Value))
		}
		write("        .method(%s, %s)\n        .build()\n    OkHttpClient().newCall(request).execute().use {\n        println(it.body?.string())\n    }\n}", kotlin(r.method), payload)
	case "Go (net/http)":
		reader := "nil"
		write("package main\n\nimport (\n\t\"io\"\n\t\"net/http\"\n\t\"os\"\n")
		if hasBody {
			write("\t\"strings\"\n")
			reader = "strings.NewReader(" + strconv.Quote(body) + ")"
		}
		write(")\n\nfunc main() {\n\treq, err := http.NewRequest(%s, %s, %s)\n\tif err != nil { panic(err) }\n", method, address, reader)
		for _, h := range r.headers {
			if h.Key == "Host" {
				write("\treq.Host = %q\n", h.Value)
			} else {
				write("\treq.Header.Add(%q, %q)\n", h.Key, h.Value)
			}
		}
		write("\tres, err := http.DefaultClient.Do(req)\n\tif err != nil { panic(err) }\n\tdefer res.Body.Close()\n\tio.Copy(os.Stdout, res.Body)\n}")
	case "Java (HttpClient)":
		publisher := "HttpRequest.BodyPublishers.noBody()"
		if hasBody {
			publisher = "HttpRequest.BodyPublishers.ofString(" + quoted + ")"
		}
		write("import java.net.URI;\nimport java.net.http.*;\n\nclass Main {\n  public static void main(String[] args) throws Exception {\n    var request = HttpRequest.newBuilder(URI.create(%s))\n", address)
		for _, h := range r.headers {
			write("        .header(%s, %s)\n", codeLiteral(h.Key), codeLiteral(h.Value))
		}
		write("        .method(%s, %s)\n        .build();\n    var response = HttpClient.newHttpClient().send(request, HttpResponse.BodyHandlers.ofString());\n    System.out.println(response.body());\n  }\n}", method, publisher)
	case "JavaScript (Fetch)", "Node.js (Fetch)":
		write("fetch(%s, {\n  method: %s,\n  headers: %s", address, method, object)
		if hasBody {
			write(",\n  body: %s", quoted)
		}
		write("\n})\n  .then(response => response.text())\n  .then(console.log)\n  .catch(console.error);")
	case "JavaScript (Axios)", "Node.js (Axios)", "JavaScript (jQuery)":
		jquery := target == "JavaScript (jQuery)"
		if jquery {
			write("$.ajax({\n  processData: false,\n")
		} else {
			if target == "Node.js (Axios)" {
				write("const axios = require('axios');\n\n")
			} else {
				write("import axios from 'axios';\n\n")
			}
			write("axios({\n")
		}
		write("  url: %s,\n  method: %s,\n  headers: %s", address, method, object)
		if hasBody {
			write(",\n  data: %s", quoted)
		}
		if jquery {
			write("\n}).done(console.log).fail(console.error);")
		} else {
			write("\n}).then(response => console.log(response.data)).catch(console.error);")
		}
	case "JavaScript (XHR)":
		write("const xhr = new XMLHttpRequest();\nxhr.open(%s, %s);\n", method, address)
		for _, h := range r.headers {
			write("xhr.setRequestHeader(%s, %s);\n", codeLiteral(h.Key), codeLiteral(h.Value))
		}
		if !hasBody {
			quoted = ""
		}
		write("xhr.onload = () => console.log(xhr.responseText);\nxhr.send(%s);", quoted)
	case "Python (requests)", "Python (httpx)":
		lib, arg := "requests", "data"
		if target == "Python (httpx)" {
			lib, arg = "httpx", "content"
		}
		write("import %s\n\nresponse = %s.request(\n  %s, %s,\n  headers=%s", lib, lib, method, address, object)
		if hasBody {
			write(",\n  %s=%s.encode('utf-8')", arg, quoted)
		}
		write("\n)\nprint(response.text)")
	case "PHP (cURL)":
		php := func(s string) string { return "'" + strings.NewReplacer("\\", "\\\\", "'", "\\'").Replace(s) + "'" }
		write("<?php\n$ch = curl_init(%s);\ncurl_setopt_array($ch, [\n  CURLOPT_CUSTOMREQUEST => %s,\n  CURLOPT_RETURNTRANSFER => true,\n  CURLOPT_HTTPHEADER => [\n", php(r.address), php(r.method))
		for _, h := range r.headers {
			write("    %s,\n", php(h.Key+": "+h.Value))
		}
		write("  ],\n")
		if hasBody {
			write("  CURLOPT_POSTFIELDS => %s,\n", php(body))
		}
		write("]);\necho curl_exec($ch);\ncurl_close($ch);")
	}
	return b.String()
}
