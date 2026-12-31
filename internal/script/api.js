(function (global, host) {
    "use strict";
    delete global.__revaHost;

    function toStr(v) { return v === undefined || v === null ? "" : String(v); }

    function scope(name) {
        function get(key) { return host.scopeGet(name, String(key)); }
        function unset(key) { host.scopeSet(name, String(key), "", true); }
        function toObject() { return Object.assign(Object.create(null), host.scopeObject(name)); }
        function replaceIn(template) {
            const seen = new WeakMap();
            function expand(value) {
                if (value === urlProxy) value = host.url();
                if (typeof value === "string") return host.replaceIn(name, value);
                if (!value || typeof value !== "object") return value;
                if (!Array.isArray(value) && Object.prototype.toString.call(value) !== "[object Object]") return value;
                if (seen.has(value)) return seen.get(value);
                const copy = Array.isArray(value) ? new Array(value.length) : {};
                seen.set(value, copy);
                Object.keys(value).forEach(key => Object.defineProperty(copy, key, {
                    value: expand(value[key]), enumerable: true, writable: true, configurable: true
                }));
                return copy;
            }
            return expand(template);
        }
        return {
            get, unset, toObject, replaceIn,
            set(key, value) { host.scopeSet(name, String(key), String(value), false); },
            has(key) { return get(key) !== undefined; },
            clear() { Object.keys(toObject()).forEach(unset); }
        };
    }

    var queryAPI = {
        add: function (q) {
            if (typeof q === "string") {
                var idx = q.indexOf("=");
                if (idx >= 0) host.addQuery(q.slice(0, idx), q.slice(idx + 1));
                else host.addQuery(q, "");
                return;
            }
            host.addQuery(toStr(q && q.key), toStr(q && q.value));
        },
        upsert: function (q) { host.upsertQuery(toStr(q && q.key), toStr(q && q.value)); },
        remove: function (key) { host.removeQuery(String(key)); },
        get: function (key) { return host.getQuery(String(key)); },
        all: function () { return copyRows(host.allQuery()); },
        has: function (key) { return this.get(key) !== undefined; },
        toObject: function () { return rowsToObject(this.all()); }
    };

    var urlProxy = {
        __revaURL: true,
        query: queryAPI,
        toString: function () { return host.url(); },
        valueOf: function () { return host.url(); },
        indexOf: function (s, pos) { return host.url().indexOf(s, pos); },
        lastIndexOf: function (s, pos) { return host.url().lastIndexOf(s, pos); },
        includes: function (s) { return host.url().indexOf(String(s)) !== -1; },
        slice: function (a, b) { return b === undefined ? host.url().slice(a) : host.url().slice(a, b); },
        substring: function (a, b) { return b === undefined ? host.url().substring(a) : host.url().substring(a, b); },
        split: function (sep, lim) { return lim === undefined ? host.url().split(sep) : host.url().split(sep, lim); },
        replace: function (a, b) { return host.url().replace(a, b); },
        startsWith: function (s) { return host.url().indexOf(String(s)) === 0; },
        endsWith: function (s) {
            var u = host.url(), sub = String(s);
            return sub.length <= u.length && u.indexOf(sub, u.length - sub.length) !== -1;
        },
        toLowerCase: function () { return host.url().toLowerCase(); },
        toUpperCase: function () { return host.url().toUpperCase(); },
        trim: function () { return host.url().trim(); }
    };
    Object.defineProperty(urlProxy, "length", {
        get: function () { return host.url().length; },
        enumerable: true
    });

    var bodyAPI = {
        update: function (val) {
            if (typeof val === "string") {
                host.setBodyRaw(val);
                return;
            }
            if (val && typeof val === "object") {
                if (val.mode !== undefined) host.setBodyMode(String(val.mode));
                if (val.raw !== undefined) host.setBodyRaw(String(val.raw));
                if (Array.isArray(val.urlencoded)) host.setBodyURLEncoded(val.urlencoded);
                if (Array.isArray(val.formdata)) host.setBodyFormData(val.formdata);
            }
        }
    };
    Object.defineProperties(bodyAPI, {
        mode: {
            get: function () { return host.bodyMode(); },
            set: function (v) { host.setBodyMode(String(v)); },
            enumerable: true
        },
        raw: {
            get: function () { return host.bodyRaw(); },
            set: function (v) { host.setBodyRaw(String(v)); },
            enumerable: true
        },
        urlencoded: {
            get: function () { return host.bodyURLEncoded(); },
            set: function (v) { if (Array.isArray(v)) host.setBodyURLEncoded(v); },
            enumerable: true
        },
        formdata: {
            get: function () { return host.bodyFormData(); },
            set: function (v) { if (Array.isArray(v)) host.setBodyFormData(v); },
            enumerable: true
        }
    });

    function copyRows(rows) {
        var copy = [];
        for (var i = 0; i < rows.length; i++) {
            copy.push({key: rows[i].key, value: rows[i].value});
        }
        return copy;
    }

    function rowsToObject(rows) {
        return Object.fromEntries(copyRows(rows).map(row => [row.key, row.value]));
    }

    var request = {
        headers: {
            add: function (h) { host.addHeader(String(h.key), String(h.value)); },
            upsert: function (h) { host.upsertHeader(String(h.key), String(h.value)); },
            remove: function (key) { host.removeHeader(String(key)); },
            get: function (key) { return host.getRequestHeader(String(key)); },
            has: function (key) { return host.getRequestHeader(String(key)) !== undefined; },
            all: function () { return copyRows(host.requestHeaders()); },
            toObject: function () { return rowsToObject(host.requestHeaders()); }
        },
        body: bodyAPI
    };
    Object.defineProperties(request, {
        url: {
            get: function () { return urlProxy; },
            set: function (value) { host.setURL(String(value)); },
            enumerable: true
        },
        method: {
            get: function () { return host.method(); },
            set: function (value) { host.setMethod(String(value)); },
            enumerable: true
        }
    });

    function collectionMethods(list) {
        list.each = fn => list.all().forEach(fn);
        list.count = () => list.all().length;
        list.idx = index => list.all()[index];
        list.find = fn => list.all().find(fn);
        list.map = fn => list.all().map(fn);
        list.filter = fn => list.all().filter(fn);
        list.toJSON = list.all;
    }
    collectionMethods(queryAPI);
    collectionMethods(request.headers);
    urlProxy.getQueryString = () => host.url().split("#")[0].split("?").slice(1).join("?");
    urlProxy.getPath = () => builtIn("url").parse(host.url()).pathname;
    urlProxy.getHost = () => builtIn("url").parse(host.url()).hostname;
    urlProxy.getPathWithQuery = () => builtIn("url").parse(host.url()).path;
    urlProxy.toJSON = urlProxy.toString;
    request.toJSON = () => ({url:host.url(), method:host.method(), header:request.headers.all(), body:bodyAPI});
    var legacyRequest = Object.freeze({
        get url() { return host.url(); },
        get method() { return host.method(); },
        get headers() { return rowsToObject(host.requestHeaders()); },
        get data() {
            switch (host.bodyMode()) {
                case "raw": case "json": return host.bodyRaw();
                case "urlencoded": return rowsToObject(host.bodyURLEncoded());
                case "form-data": return rowsToObject(host.bodyFormData());
                default: return {};
            }
        }
    });

    function unwrap(v) {
        return v && typeof v === "object" && v.__revaURL ? v.toString() : v;
    }

    function deepEqual(a, b, seen) {
        a = unwrap(a);
        b = unwrap(b);
        if (a === b || (a !== a && b !== b)) return true;
        if (!a || !b || typeof a !== "object" || typeof b !== "object") return false;
        if (Array.isArray(a) !== Array.isArray(b)) return false;
        if (a instanceof Date || b instanceof Date) return a instanceof Date && b instanceof Date && +a === +b;
        if (a instanceof RegExp || b instanceof RegExp) return a instanceof RegExp && b instanceof RegExp && String(a) === String(b);
        if (Array.isArray(a) && a.length !== b.length) return false;
        for (var i = 0; i < seen.length; i++) {
            if (seen[i][0] === a && seen[i][1] === b) return true;
        }
        seen.push([a, b]);
        var ak = Object.keys(a), bk = Object.keys(b);
        return ak.length === bk.length && ak.every(function (k) {
            return Object.prototype.hasOwnProperty.call(b, k) && deepEqual(a[k], b[k], seen);
        });
    }

    function expect(value, message, response) {
        value = unwrap(value);
        var negate = false, deep = false;
        var chain = {};

        function has(key) {
            return value != null && key in Object(value);
        }
        function compare(actual, expected) {
            return deep ? deepEqual(actual, expected, []) : actual === expected;
        }
        function check(ok, detail, nextValue) {
            if (!!ok === negate) {
                throw new Error((message ? message + ": " : "") + (negate ? "Unexpected match: " : "") + detail);
            }
            if (arguments.length === 3) value = nextValue;
            return chain;
        }
        function getter(name, read) {
            Object.defineProperty(chain, name, {get: read});
        }

        ["to", "be", "been", "is", "that", "which", "and", "has", "have", "with", "at", "of", "same"].forEach(function (name) {
            chain[name] = chain;
        });
        getter("not", function () { negate = true; return chain; });
        getter("deep", function () { deep = true; return chain; });
        chain.equal = chain.equals = chain.eq = function (expected) {
            expected = unwrap(expected);
            return check(compare(value, expected), "Expected " + String(value) + " to equal " + String(expected));
        };
        chain.eql = chain.eqls = function (expected) {
            return check(deepEqual(value, expected, []), "Expected deeply equal values");
        };
        chain.above = chain.gt = chain.greaterThan = function (expected) {
            return check(value > expected, "Expected " + String(value) + " to be above " + String(expected));
        };
        chain.below = chain.lt = chain.lessThan = function (expected) {
            return check(value < expected, "Expected " + String(value) + " to be below " + String(expected));
        };
        chain.least = chain.gte = function (expected) {
            return check(value >= expected, "Expected " + String(value) + " to be at least " + String(expected));
        };
        chain.most = chain.lte = function (expected) {
            return check(value <= expected, "Expected " + String(value) + " to be at most " + String(expected));
        };
        chain.within = function (low, high) {
            return check(value >= low && value <= high, "Expected value within " + low + " to " + high);
        };
        chain.a = chain.an = function (type) {
            var actual = Object.prototype.toString.call(value).slice(8, -1).toLowerCase();
            return check(actual === String(type).toLowerCase(), "Expected type " + type + ", received " + actual);
        };
        chain.property = function (key, expected) {
            var present = has(key);
            var actual = present ? value[key] : undefined;
            return check(present && (arguments.length === 1 || compare(actual, expected)), "Expected property " + key, actual);
        };
        chain.length = chain.lengthOf = function (length) {
            return check(has("length") && value.length === length, "Expected length " + length);
        };
        chain.match = function (pattern) {
            return check(RegExp.prototype.exec.call(pattern, value) !== null, "Expected value to match " + pattern);
        };
        chain.oneOf = function (items) {
            return check(items.some(function (item) { return compare(value, item); }), "Expected value in the given list");
        };
        chain.include = chain.includes = chain.contain = chain.contains = function (expected) {
            expected = unwrap(expected);
            var ok = false;
            if (typeof value === "string") ok = value.indexOf(String(expected)) !== -1;
            else if (Array.isArray(value)) ok = value.some(function (item) { return compare(item, expected); });
            else if (value && expected && typeof value === "object" && typeof expected === "object") {
                ok = Object.keys(expected).every(function (k) {
                    return Object.prototype.hasOwnProperty.call(value, k) && deepEqual(value[k], expected[k], []);
                });
            }
            return check(ok, "Expected value to include " + String(expected));
        };

        chain.status = function (status) {
            var actual = value && value.status;
            var reason = typeof actual === "string" ? actual.replace(/^\d{3} /, "") : actual;
            return check(value != null && (value.code === status || actual === status || reason === status),
                "Expected status " + status + ", received " + (value && value.code));
        };
        chain.header = function (name, expected) {
            var actual = value && value.headers ? value.headers.get(name) : undefined;
            return check(actual !== undefined && (arguments.length === 1 || actual === expected), "Expected response header " + name);
        };
        chain.body = function (expected) {
            var actual = value.text();
            var matched = arguments.length === 0 ? actual.length > 0 : actual === expected;
            if (expected instanceof RegExp) matched = RegExp.prototype.exec.call(expected, actual) !== null;
            return check(matched, "Expected matching response body");
        };
        chain.jsonBody = function (key, expected) {
            var actual = value.json();
            if (arguments.length === 0) return check(true, "Expected a JSON response body");
            if (arguments.length === 1 && typeof key !== "string") {
                return check(deepEqual(actual, key, []), "Expected matching JSON response body");
            }
            var path = actual != null && Object.prototype.hasOwnProperty.call(actual, key) ?
                [key] : key.replace(/^\[(\d+)\]/, "$1").replace(/\[(\d+)\]/g, ".$1").split(".");
            var present = path.every(function (part) {
                if (actual == null || !Object.prototype.hasOwnProperty.call(actual, part)) return false;
                actual = actual[part];
                return true;
            });
            return check(present && (arguments.length === 1 || deepEqual(actual, expected, [])),
                "Expected JSON response property " + key);
        };

        if (response) {
            function httpStatus(name, low, high) {
                getter(name, function () {
                    return check(value.code >= low && value.code <= high, "Expected HTTP " + name + ", received " + value.code);
                });
            }
            httpStatus("info", 100, 199);
            httpStatus("success", 200, 299);
            httpStatus("redirection", 300, 399);
            httpStatus("error", 400, 599);
            httpStatus("clientError", 400, 499);
            httpStatus("serverError", 500, 599);
            httpStatus("ok", 200, 200);
            httpStatus("accepted", 202, 202);
            httpStatus("badRequest", 400, 400);
            httpStatus("unauthorized", 401, 401);
            httpStatus("forbidden", 403, 403);
            httpStatus("notFound", 404, 404);
            httpStatus("rateLimited", 429, 429);
            getter("json", function () {
                var valid = true;
                try { value.json(); } catch (_) { valid = false; }
                return check(valid, "Expected a JSON response body");
            });
        } else {
            getter("ok", function () { return check(!!value, "Expected a truthy value"); });
        }
        getter("true", function () { return check(value === true, "Expected true"); });
        getter("false", function () { return check(value === false, "Expected false"); });
        getter("null", function () { return check(value === null, "Expected null"); });
        getter("undefined", function () { return check(value === undefined, "Expected undefined"); });
        getter("exist", function () { return check(value != null, "Expected a non-null value"); });
        getter("empty", function () {
            var sized = typeof value === "string" || Array.isArray(value);
            var empty = sized ? value.length === 0 : value && typeof value === "object" && Object.keys(value).length === 0;
            return check(empty, "Expected an empty value");
        });
        return chain;
    }

    function responseAPI(meta, headers, readText) {
        collectionMethods(headers);
        headers.has = function (name) { return headers.get(name) !== undefined; };
        var readHeaders = headers.all;
        headers.all = function () { return copyRows(readHeaders()); };
        headers.toJSON = headers.all;
        headers.toObject = function () { return rowsToObject(readHeaders()); };
        return {
            code: meta.code,
            status: meta.status,
            responseTime: meta.responseTime,
            responseSize: meta.responseSize,
            headers: headers,
            text: readText,
            size: () => ({body: meta.responseSize, total: meta.responseSize}),
            toJSON: () => ({code:meta.code,status:meta.status,header:headers.all(),body:readText(),responseTime:meta.responseTime}),
            json: function () { return JSON.parse(readText()); },
            get to() { return expect(this, undefined, true); }
        };
    }

    // Cookies & CookieJar API
    var cookieJarAPI = {
        get: function (url, name, cb) {
            var res = host.jarGet(String(url), String(name));
            if (typeof cb === "function") cb(res.err ? new Error(res.err) : null, res.err ? undefined : res.value);
            return res.value;
        },
        getAll: function (url, cb) {
            var res = host.jarGetAll(String(url));
            if (typeof cb === "function") cb(res.err ? new Error(res.err) : null, res.err ? undefined : res.cookies);
            return res.cookies;
        },
        set: function (url, name, value, cb) {
            var errMsg = host.jarSet(String(url), String(name), String(value));
            if (typeof cb === "function") cb(errMsg ? new Error(errMsg) : null);
        },
        unset: function (url, name, cb) {
            var errMsg = host.jarUnset(String(url), String(name));
            if (typeof cb === "function") cb(errMsg ? new Error(errMsg) : null);
        },
        clear: function (url, cb) {
            var errMsg = host.jarClear(String(url));
            if (typeof cb === "function") cb(errMsg ? new Error(errMsg) : null);
        }
    };

    var cookiesAPI = {
        get: function (name) { return this.toObject()[String(name)]; },
        has: function (name) { return this.toObject()[String(name)] !== undefined; },
        toObject: function () { return Object.assign(Object.create(null), host.cookiesObject()); },
        jar: function () { return cookieJarAPI; }
    };

    // Bounded pm.sendRequest
    function sendRequestSync(reqSpec) {
        var normalized = {};
        if (typeof reqSpec === "string") {
            normalized.url = reqSpec;
            normalized.method = "GET";
        } else if (reqSpec && typeof reqSpec === "object") {
            normalized.url = toStr(reqSpec.url);
            normalized.method = toStr(reqSpec.method || "GET");
            if (Array.isArray(reqSpec.header)) {
                normalized.headers = reqSpec.header;
            } else if (reqSpec.header && typeof reqSpec.header === "object") {
                var arr = [];
                Object.keys(reqSpec.header).forEach(function (k) {
                    arr.push({key: k, value: toStr(reqSpec.header[k])});
                });
                normalized.headers = arr;
            } else if (Array.isArray(reqSpec.headers)) {
                normalized.headers = reqSpec.headers;
            } else if (reqSpec.headers && typeof reqSpec.headers === "object") {
                var arr2 = [];
                Object.keys(reqSpec.headers).forEach(function (k) {
                    arr2.push({key: k, value: toStr(reqSpec.headers[k])});
                });
                normalized.headers = arr2;
            }
            if (typeof reqSpec.body === "string") {
                normalized.body = {mode: "raw", raw: reqSpec.body};
            } else if (reqSpec.body && typeof reqSpec.body === "object") {
                normalized.body = reqSpec.body;
            }
        } else {
            throw new TypeError("sendRequest requires a URL string or request object");
        }
        var out = host.sendRequest(normalized);
        if (out.err) throw new Error(out.err);
        var hdrs = out.headers || [];
        return responseAPI(out, {
            get: function (name) {
                var target = String(name).toLowerCase();
                for (var i = 0; i < hdrs.length; i++) {
                    if (String(hdrs[i].key).toLowerCase() === target) return hdrs[i].value;
                }
                return undefined;
            },
            all: function () { return hdrs; }
        }, function () { return out.body; });
    }

    function sendRequest(reqSpec, callback) {
        if (typeof callback !== "function") {
            return Promise.resolve().then(() => sendRequestSync(reqSpec));
        }
        var response;
        try {
            response = sendRequestSync(reqSpec);
        } catch (error) {
            callback(error, null);
            return;
        }
        callback(null, response);
    }

    const timers = {};
    function schedule(fn, delay, repeat, args) {
        if (typeof fn !== "function") throw new TypeError("Expected a callback");
        return host.schedule(() => fn(...args), Number(delay) || 0, repeat);
    }
    timers.setTimeout = (fn, ms, ...args) => schedule(fn, ms, false, args);
    timers.setInterval = (fn, ms, ...args) => schedule(fn, ms, true, args);
    timers.setImmediate = (fn, ...args) => schedule(fn, 0, false, args);
    timers.clearInterval = timers.clearTimeout = timers.clearImmediate = id => host.cancel(Number(id));
    Object.assign(global, timers);
    global.crypto = {
        randomUUID: () => host.uuid(),
        getRandomValues(view) {
            if (!ArrayBuffer.isView(view) || view.byteLength > 65536) throw new TypeError("Invalid random buffer");
            new Uint8Array(view.buffer, view.byteOffset, view.byteLength).set(host.randomBytes(view.byteLength));
            return view;
        }
    };

    const libraries = Object.create(null);
    const nodeModules = ["path","assert","buffer","util","url","punycode","querystring","string_decoder","stream","events"];
    function library(name) {
        if (name in libraries) return libraries[name];
        const factory = host.builtin(name);
        if (!factory) return undefined;
        // Lodash reads the previous global _ during initialization.
        libraries[name] = undefined;
        try {
            return libraries[name] = factory(global, global, {
                env: {}, cwd: () => "/", nextTick: (fn,...args) => Promise.resolve().then(() => fn(...args))
            });
        } catch (err) {
            delete libraries[name];
            throw err;
        }
    }
    const aliases = {CryptoJS:"crypto-js", JSON5:"json5", JSEncrypt:"jsencrypt", sm:"sm-crypto-v2",
        "sm-crypto":"sm-crypto-v2", _:"lodash", X2JS:"x2js"};
    function builtIn(name) {
        if (name.startsWith("node:")) name = name.slice(5);
        if (name === "timers") return timers;
        if (nodeModules.includes(name)) return library("node")[name];
        if (name === "uuid") {
            // Support both the older callable UUID module and the modern named exports.
            if (!libraries.uuidAPI) {
                const uuid = library("uuid");
                libraries.uuidAPI = Object.assign((...args) => uuid.v4(...args), uuid);
            }
            return libraries.uuidAPI;
        }
        if (name === "jsonpath") {
            if (!libraries.jsonpath) {
                const {JSONPath} = library("jsonpath-plus");
                const query = (json,path,count) => JSONPath({json,path}).slice(0,count);
                libraries.jsonpath = {JSONPath, query, value:(json,path)=>query(json,path,1)[0],
                    paths:(json,path)=>JSONPath({json,path,resultType:"path"}).map(p=>JSONPath.toPathArray(p)),
                    nodes:(json,path)=>JSONPath({json,path,resultType:"all"}).map(node=>({
                        path:JSONPath.toPathArray(node.path), value:node.value
                    })),
                    parent:(json,path)=>JSONPath({json,path,resultType:"parent"})[0]};
            }
            return libraries.jsonpath;
        }
        if (Object.prototype.hasOwnProperty.call(aliases,name)) name = aliases[name];
        if (name === "crypto-js" && !libraries[name]) {
            const api = library(name);
            const decrypt = api.AES.decrypt;
            // Older Reva versions stored base64(IV || ciphertext) for string passphrases.
            api.AES.decrypt = function(ciphertext, key, config) {
                if (typeof ciphertext === "string" && typeof key === "string" &&
                    !config && !ciphertext.startsWith("U2FsdGVkX1")) {
                    const raw = api.enc.Base64.parse(ciphertext);
                    if (raw.sigBytes >= 32 && raw.sigBytes % 16 === 0) {
                        const iv = api.lib.WordArray.create(raw.words.slice(0,4));
                        const data = api.lib.WordArray.create(raw.words.slice(4));
                        return decrypt({ciphertext:data}, api.SHA256(key), {iv});
                    }
                }
                return decrypt(ciphertext, key, config);
            };
            return api;
        }
        if (name === "jsencrypt") {
            const mod = library(name);
            const RSA = mod.JSEncrypt || mod.default || mod;
            if (!libraries.RSA) {
                libraries.RSA = class extends RSA {
                    encrypt(message) {
                        try { return host.rsaEncrypt(this.getPublicKey(), String(message)); }
                        catch (_) { return false; }
                    }
                    decrypt(ciphertext) {
                        try { return host.rsaDecrypt(this.getPrivateKey(), String(ciphertext)); }
                        catch (_) { return false; }
                    }
                    getKey(callback) {
                        if (this.key) return super.getKey(callback);
                        const generate = () => {
                            if (!this.key) this.setPrivateKey(host.rsaKey(this.default_key_size, this.default_public_exponent));
                            return this.key;
                        };
                        if (typeof callback !== "function") return generate();
                        timers.setImmediate(() => { generate(); callback(); });
                    }
                };
            }
            return libraries.RSA;
        }
        return library(name);
    }

    // Sandboxed CommonJS require()
    var moduleCache = {};
    var loadingModules = {};

    function requireModule(name) {
        name = String(name);
        const builtin = builtIn(name);
        if (builtin !== undefined) return builtin;
        var loaded = host.loadModule(name);
        if (loaded.err) {
            throw new Error(loaded.err);
        }
        var id = loaded.id;
        if (Object.prototype.hasOwnProperty.call(moduleCache, id)) {
            return moduleCache[id].exports;
        }
        if (loadingModules[id]) {
            throw new Error("Circular require detected: " + name);
        }
        var mod = { exports: {} };
        loadingModules[id] = true;
        try {
            var fn = new Function("exports", "require", "module", loaded.source);
            fn(mod.exports, requireModule, mod);
            moduleCache[id] = mod;
            return mod.exports;
        } finally {
            delete loadingModules[id];
        }
    }

    let chaiExpect;
    function expectValue(value, message) {
        if (!chaiExpect) {
            const chai = library("chai");
            // Reva historically compares nested properties in object inclusions.
            for (const name of ["include","includes","contain","contains"]) {
                chai.Assertion.overwriteChainableMethod(name, original => function(expected) {
                    const actual = chai.util.flag(this, "object");
                    if (actual && Object.prototype.toString.call(actual) === "[object Object]" &&
                        expected && typeof expected === "object") chai.util.flag(this, "deep", true);
                    return original.apply(this, arguments);
                }, original => function() { return original.apply(this, arguments); });
            }
            chaiExpect = chai.expect;
        }
        return chaiExpect(unwrap(value), message);
    }

    var testIndex = 0;
    var pm = {
        request: request,
        environment: scope("environment"),
        globals: Object.assign(scope("globals"), { clear() {} }),
        variables: scope("variables"),
        iterationData: scope("iterationData"),
        collectionVariables: scope("collectionVariables"),
        vault: {
            async get(key) { return host.vaultGet(String(key)); },
            async set(key, value) { host.vaultSet(String(key), String(value)); },
            async unset(key) { host.vaultUnset(String(key)); }
        },
        visualizer: {
            set(template, data, options) {
                const render = library("handlebars").compile(String(template), options);
                host.visualize(render(data || {}));
            },
            clear() { host.visualize(""); }
        },
        info: host.info,
        cookies: cookiesAPI,
        sendRequest: sendRequest,
        uuid: function () { return host.uuid(); },
        getTimestamp: function () { return host.timestamp(); },
        expect: function (value, message) {
            if (value && typeof value.text === "function" && value.headers && value.code !== undefined)
                return expect(value, message, true);
            return expectValue(value, message);
        },
        test: function (name, fn) {
            var index = host.startTest(String(name));
            var finished = false;
            function complete(passed, message) {
                if (finished) return;
                finished = true;
                host.finishTest(index, passed, message);
            }
            function fail(error) {
                complete(false, error && error.message ? String(error.message) : String(error));
            }
            try {
                if (typeof fn !== "function") throw new Error("pm.test requires a function");
                var result = fn.length === 0 ? fn() : fn(error => {
                    if (error) fail(error);
                    else complete(true, "");
                });
                function finish(result) {
                    complete(result !== false, result === false ? "Test returned false" : "");
                }
                if (result && typeof result.then === "function") Promise.resolve(result).then(finish, fail);
                else if (fn.length === 0) finish(result);
            } catch (e) {
                fail(e);
            }
            testIndex++;
            return pm;
        }
    };
    pm.test.skip = function () { testIndex++; return pm; };
    pm.test.index = function () { return testIndex; };

    if (host.response) {
        pm.response = responseAPI(host.response, {
            get: function (name) { return host.header(String(name)); },
            all: function () { return host.responseHeaders(); }
        }, host.text);
        pm.response.hasJSONField = function (pointer) { return host.hasJSONField(String(pointer)); };
        pm.response.jsonFieldEquals = function (pointer, expected) { return host.jsonFieldEquals(String(pointer), String(expected)); };
        pm.response.captureJSON = function (pointer, name) { return host.captureJSON(String(pointer), String(name)); };
    }

    global.pm = pm;
    global.request = legacyRequest;
    function lazy(name, load) {
        Object.defineProperty(global, name, { configurable:true, get:load,
            set(value) { Object.defineProperty(global, name, {value, writable:true, configurable:true}); }
        });
    }
    ["_", "uuid", "CryptoJS", "JSON5", "jsonpath", "X2JS", "chai", "moment", "dayjs", "JSEncrypt", "sm"].forEach(
        name => lazy(name, () => builtIn(name)));
    for (const name of ["sm2","sm3","sm4"]) lazy(name, () => builtIn("sm")[name]);
    lazy("x2js", () => builtIn("x2js"));
    lazy("JSONPath", () => builtIn("jsonpath").JSONPath);
    lazy("Buffer", () => builtIn("buffer").Buffer);
    global.xml2Json = xml => new (builtIn("x2js"))().xml2js(String(xml));
    global.json2Xml = obj => new (builtIn("x2js"))().js2xml(obj);
    global.md5 = value => builtIn("crypto-js").MD5(String(value)).toString();
    global.uuidv4 = () => host.uuid();
    global.base64 = value => host.base64Encode(String(value));
    global.unbase64 = value => host.base64Decode(String(value));
    global.lower = value => String(value).toLowerCase();
    global.length = value => value.length;
    global.substr = (value, start, count) => String(value).substr(start, count);
    global.concat = (...values) => values.join("");
    global.require = requireModule;
    global.postman = {
        setEnvironmentVariable:pm.environment.set, clearEnvironmentVariable:pm.environment.unset,
        getEnvironmentVariable:pm.environment.get, clearEnvironmentVariables:pm.environment.clear,
        setGlobalVariable:pm.globals.set, clearGlobalVariable:pm.globals.unset,
        getGlobalVariable:pm.globals.get, clearGlobalVariables:pm.globals.clear
    };
    lazy("environment", pm.environment.toObject);
    lazy("globals", pm.globals.toObject);
    lazy("data", pm.iterationData.toObject);
    if (pm.response) {
        lazy("responseBody", pm.response.text);
        lazy("responseHeaders", pm.response.headers.toObject);
        global.responseCode = {code:pm.response.code, name:pm.response.status};
        global.responseTime = pm.response.responseTime;
    }
    global.btoa = function (s) { return host.base64Encode(String(s)); };
    global.atob = function (s) { return host.base64Decode(String(s)); };
    function log() {
        var args = Array.prototype.slice.call(arguments);
        host.log(args.map(function (value) {
            if (value !== null && typeof value === "object") {
                if (value.__revaURL) return value.toString();
                try { return JSON.stringify(value); } catch (_) {}
            }
            return String(value);
        }).join(" "));
    }
    global.console = {log: log, debug: log, info: log, warn: log, error: log};
})(this, __revaHost);
