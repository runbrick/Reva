package toolbox

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMiddlewareProfilesPersistence(t *testing.T) {
	dir := t.TempDir()
	profiles := []MiddlewareProfile{
		{ID: "es1", Name: "Local ES", Kind: MiddlewareElasticsearch, Endpoint: "http://127.0.0.1:9200"},
		{ID: "rd1", Name: "Local Redis", Kind: MiddlewareRedis, Endpoint: "127.0.0.1:6379"},
	}
	if err := SaveMiddlewareProfiles(dir, profiles); err != nil {
		t.Fatalf("SaveMiddlewareProfiles: %v", err)
	}
	loaded, err := LoadMiddlewareProfiles(dir)
	if err != nil {
		t.Fatalf("LoadMiddlewareProfiles: %v", err)
	}
	if len(loaded) != 2 || loaded[1].Kind != MiddlewareRedis {
		t.Fatalf("loaded = %+v", loaded)
	}
}

func TestExecuteElasticsearchAndInfluxDB(t *testing.T) {
	esSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_search" || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"hits":{"total":1}}`))
	}))
	defer esSrv.Close()

	out, err := ExecuteElasticsearch(context.Background(), MiddlewareProfile{
		Kind:     MiddlewareElasticsearch,
		Endpoint: esSrv.URL,
	}, "POST", "/_search", `{"query":{"match_all":{}}}`)
	if err != nil || !strings.Contains(out, `"total": 1`) {
		t.Fatalf("ES out=%q err=%v", out, err)
	}

	influxSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/write" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.URL.Path == "/api/v2/query" && r.Header.Get("Authorization") == "Token sec" {
			_, _ = w.Write([]byte("result,table,_value\n,0,42"))
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer influxSrv.Close()

	prof := MiddlewareProfile{Kind: MiddlewareInfluxDB, Endpoint: influxSrv.URL, Token: "sec", Org: "demo", Bucket: "metrics"}
	qOut, err := ExecuteInfluxDB(context.Background(), prof, "query", `from(bucket:"metrics")`)
	if err != nil || !strings.Contains(qOut, "42") {
		t.Fatalf("Influx query out=%q err=%v", qOut, err)
	}
	wOut, err := ExecuteInfluxDB(context.Background(), prof, "write", "cpu,host=a usage=0.5")
	if err != nil || !strings.Contains(wOut, "204") {
		t.Fatalf("Influx write out=%q err=%v", wOut, err)
	}
}

func TestExecuteRedisRESP2(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		br := bufio.NewReader(conn)
		// Read RESP array header & lines for PING
		line, _ := br.ReadString('\n')
		if strings.HasPrefix(line, "*1") {
			_, _ = br.ReadString('\n')
			_, _ = br.ReadString('\n')
			_, _ = conn.Write([]byte("+PONG\r\n"))
		}
	}()

	out, err := ExecuteRedis(context.Background(), MiddlewareProfile{
		Kind:     MiddlewareRedis,
		Endpoint: ln.Addr().String(),
	}, "PING")
	if err != nil || out != "PONG" {
		t.Fatalf("Redis PING = %q, %v; want PONG", out, err)
	}
}

func TestExecuteKafkaMockBroker(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				var size int32
				if err := binary.Read(c, binary.BigEndian, &size); err != nil {
					return
				}
				req := make([]byte, size)
				if _, err := io.ReadFull(c, req); err != nil {
					return
				}
				apiKey := int16(binary.BigEndian.Uint16(req[0:2]))
				corrID := int32(binary.BigEndian.Uint32(req[4:8]))

				var resp bytes.Buffer
				_ = binary.Write(&resp, binary.BigEndian, corrID)
				switch apiKey {
				case 3: // Metadata
					_ = binary.Write(&resp, binary.BigEndian, int32(1)) // 1 broker
					_ = binary.Write(&resp, binary.BigEndian, int32(1)) // node 1
					_ = binary.Write(&resp, binary.BigEndian, int16(9))
					resp.WriteString("127.0.0.1")
					_ = binary.Write(&resp, binary.BigEndian, int32(9092))
					_ = binary.Write(&resp, binary.BigEndian, int32(1)) // 1 topic
					_ = binary.Write(&resp, binary.BigEndian, int16(0)) // err=0
					_ = binary.Write(&resp, binary.BigEndian, int16(6))
					resp.WriteString("orders")
					_ = binary.Write(&resp, binary.BigEndian, int32(0)) // 0 partitions
				case 0: // Produce
					_ = binary.Write(&resp, binary.BigEndian, int32(1))
					_ = binary.Write(&resp, binary.BigEndian, int16(6))
					resp.WriteString("orders")
					_ = binary.Write(&resp, binary.BigEndian, int32(1))
					_ = binary.Write(&resp, binary.BigEndian, int32(0))
					_ = binary.Write(&resp, binary.BigEndian, int16(0))
					_ = binary.Write(&resp, binary.BigEndian, int64(7))
				}
				var frame bytes.Buffer
				_ = binary.Write(&frame, binary.BigEndian, int32(resp.Len()))
				frame.Write(resp.Bytes())
				_, _ = c.Write(frame.Bytes())
			}(conn)
		}
	}()

	prof := MiddlewareProfile{Kind: MiddlewareKafka, Endpoint: ln.Addr().String()}
	meta, err := ExecuteKafka(context.Background(), prof, KafkaMetadata, "", "")
	if err != nil || !strings.Contains(meta, "orders") {
		t.Fatalf("KafkaMetadata = %q, err=%v", meta, err)
	}
	prod, err := ExecuteKafka(context.Background(), prof, KafkaProduce, "orders", "hello")
	if err != nil || !strings.Contains(prod, "offset=7") {
		t.Fatalf("KafkaProduce = %q, err=%v", prod, err)
	}
}
