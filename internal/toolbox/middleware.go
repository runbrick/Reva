package toolbox

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
)

// MiddlewareKind identifies a supported middleware/datastore client.
type MiddlewareKind string

const (
	MiddlewareElasticsearch MiddlewareKind = "elasticsearch"
	MiddlewareInfluxDB      MiddlewareKind = "influxdb"
	MiddlewareRedis         MiddlewareKind = "redis"
	MiddlewareKafka         MiddlewareKind = "kafka"
)

// MiddlewareKinds lists all supported middleware clients in display order.
var MiddlewareKinds = []MiddlewareKind{
	MiddlewareElasticsearch,
	MiddlewareInfluxDB,
	MiddlewareRedis,
	MiddlewareKafka,
}

// MiddlewareProfile stores a reusable connection configuration for middleware clients.
type MiddlewareProfile struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Kind     MiddlewareKind `json:"kind"`
	Endpoint string         `json:"endpoint"` // e.g. http://127.0.0.1:9200 or 127.0.0.1:6379
	Username string         `json:"username,omitempty"`
	Password string         `json:"password,omitempty"`
	Token    string         `json:"token,omitempty"`
	Org      string         `json:"org,omitempty"`
	Bucket   string         `json:"bucket,omitempty"`
}

const middlewareProfilesFile = "middleware_profiles.json"

type middlewareProfilesDoc struct {
	SchemaVersion int                 `json:"schemaVersion"`
	Profiles      []MiddlewareProfile `json:"profiles"`
}

// LoadMiddlewareProfiles reads saved middleware profiles from dir.
func LoadMiddlewareProfiles(dir string) ([]MiddlewareProfile, error) {
	if dir == "" {
		var err error
		dir, err = storage.Dir()
		if err != nil {
			return nil, err
		}
	}
	var doc middlewareProfilesDoc
	if err := storage.ReadJSON(filepath.Join(dir, middlewareProfilesFile), &doc); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return doc.Profiles, nil
}

// SaveMiddlewareProfiles writes profiles atomically to dir.
func SaveMiddlewareProfiles(dir string, profiles []MiddlewareProfile) error {
	if dir == "" {
		var err error
		dir, err = storage.Dir()
		if err != nil {
			return err
		}
	}
	return storage.WriteJSON(filepath.Join(dir, middlewareProfilesFile), middlewareProfilesDoc{
		SchemaVersion: model.SchemaVersion,
		Profiles:      profiles,
	})
}

// ExecuteElasticsearch sends an HTTP JSON request to an Elasticsearch cluster.
func ExecuteElasticsearch(ctx context.Context, profile MiddlewareProfile, method, path, body string) (string, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(profile.Endpoint), "/")
	if endpoint == "" {
		return "", errors.New("elasticsearch endpoint is required")
	}
	if method == "" {
		method = http.MethodGet
	}
	if path == "" {
		path = "/_cluster/health"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	var bodyReader io.Reader
	if strings.TrimSpace(body) != "" {
		bodyReader = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, strings.ToUpper(method), endpoint+path, bodyReader)
	if err != nil {
		return "", err
	}
	if bodyReader != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if profile.Token != "" {
		req.Header.Set("Authorization", "ApiKey "+profile.Token)
	} else if profile.Username != "" {
		req.SetBasicAuth(profile.Username, profile.Password)
	}

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxOutput))
	if err != nil {
		return "", err
	}
	var pretty bytes.Buffer
	if json.Indent(&pretty, raw, "", "  ") == nil {
		return fmt.Sprintf("HTTP %d\n%s", resp.StatusCode, pretty.String()), nil
	}
	return fmt.Sprintf("HTTP %d\n%s", resp.StatusCode, string(raw)), nil
}

// ExecuteInfluxDB runs a Flux/InfluxQL query or writes Line Protocol points.
// mode: "query" (Flux v2 / InfluxQL v1) or "write" (Line Protocol).
func ExecuteInfluxDB(ctx context.Context, profile MiddlewareProfile, mode, payload string) (string, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(profile.Endpoint), "/")
	if endpoint == "" {
		return "", errors.New("influxdb endpoint is required")
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "query"
	}

	var req *http.Request
	var err error
	if mode == "write" {
		q := url.Values{}
		if profile.Org != "" {
			q.Set("org", profile.Org)
		}
		if profile.Bucket != "" {
			q.Set("bucket", profile.Bucket)
		}
		target := endpoint + "/api/v2/write"
		if enc := q.Encode(); enc != "" {
			target += "?" + enc
		}
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(payload))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	} else {
		q := url.Values{}
		if profile.Org != "" {
			q.Set("org", profile.Org)
		}
		target := endpoint + "/api/v2/query"
		if enc := q.Encode(); enc != "" {
			target += "?" + enc
		}
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(payload))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/vnd.flux")
		req.Header.Set("Accept", "application/csv")
	}
	if profile.Token != "" {
		req.Header.Set("Authorization", "Token "+profile.Token)
	} else if profile.Username != "" {
		req.SetBasicAuth(profile.Username, profile.Password)
	}

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxOutput))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("HTTP %d\n%s", resp.StatusCode, strings.TrimSpace(string(raw))), nil
}

// ExecuteRedis runs a RESP2 command (e.g. "PING", "SET k v", "GET k") over TCP.
func ExecuteRedis(ctx context.Context, profile MiddlewareProfile, commandLine string) (string, error) {
	addr := strings.TrimSpace(profile.Endpoint)
	if addr == "" {
		return "", errors.New("redis address is required")
	}
	args := splitCommandArgs(commandLine)
	if len(args) == 0 {
		return "", errors.New("redis command is required")
	}

	dialer := &net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	}

	br := bufio.NewReader(conn)
	if profile.Password != "" {
		authCmd := []string{"AUTH", profile.Password}
		if profile.Username != "" {
			authCmd = []string{"AUTH", profile.Username, profile.Password}
		}
		if _, err := conn.Write(encodeRESPArray(authCmd)); err != nil {
			return "", err
		}
		if _, err := readRESP(br); err != nil {
			return "", fmt.Errorf("redis auth: %w", err)
		}
	}

	if _, err := conn.Write(encodeRESPArray(args)); err != nil {
		return "", err
	}
	return readRESP(br)
}

func encodeRESPArray(args []string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	return []byte(b.String())
}

func readRESP(r *bufio.Reader) (string, error) {
	prefix, err := r.ReadByte()
	if err != nil {
		return "", err
	}
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")

	switch prefix {
	case '+':
		return line, nil
	case '-':
		return "", errors.New(line)
	case ':':
		return line, nil
	case '$':
		n, err := strconv.Atoi(line)
		if err != nil {
			return "", err
		}
		if n < 0 {
			return "(nil)", nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", err
		}
		return string(buf[:n]), nil
	case '*':
		n, err := strconv.Atoi(line)
		if err != nil {
			return "", err
		}
		if n < 0 {
			return "(nil)", nil
		}
		items := make([]string, 0, n)
		for i := 0; i < n; i++ {
			v, err := readRESP(r)
			if err != nil {
				return "", err
			}
			items = append(items, fmt.Sprintf("%d) %s", i+1, v))
		}
		return strings.Join(items, "\n"), nil
	default:
		return "", fmt.Errorf("unexpected RESP prefix %q", prefix)
	}
}

func splitCommandArgs(line string) []string {
	var args []string
	var cur strings.Builder
	inQuote := byte(0)
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if inQuote != 0 {
			if ch == inQuote {
				inQuote = 0
			} else {
				cur.WriteByte(ch)
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			inQuote = ch
			continue
		}
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			if cur.Len() > 0 {
				args = append(args, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteByte(ch)
	}
	if cur.Len() > 0 {
		args = append(args, cur.String())
	}
	return args
}

// KafkaAction selects a Kafka wire operation.
type KafkaAction string

const (
	KafkaMetadata KafkaAction = "metadata"
	KafkaProduce  KafkaAction = "produce"
	KafkaFetch    KafkaAction = "fetch"
)

// ExecuteKafka talks directly to a Kafka broker over TCP using the Kafka v0
// binary wire protocol (Metadata, Produce, Fetch) with zero third-party deps.
func ExecuteKafka(ctx context.Context, profile MiddlewareProfile, action KafkaAction, topic, payload string) (string, error) {
	addr := strings.TrimSpace(profile.Endpoint)
	if addr == "" {
		return "", errors.New("kafka broker address is required")
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	}

	switch action {
	case KafkaMetadata, "":
		return kafkaMetadata(conn, topic)
	case KafkaProduce:
		if topic == "" {
			return "", errors.New("kafka topic is required")
		}
		return kafkaProduce(conn, topic, payload)
	case KafkaFetch:
		if topic == "" {
			return "", errors.New("kafka topic is required")
		}
		return kafkaFetch(conn, topic)
	default:
		return "", fmt.Errorf("unsupported kafka action %q", action)
	}
}

func writeKafkaFrame(w io.Writer, apiKey, apiVersion int16, corrID int32, clientID string, body []byte) error {
	var hdr bytes.Buffer
	_ = binary.Write(&hdr, binary.BigEndian, apiKey)
	_ = binary.Write(&hdr, binary.BigEndian, apiVersion)
	_ = binary.Write(&hdr, binary.BigEndian, corrID)
	_ = binary.Write(&hdr, binary.BigEndian, int16(len(clientID)))
	hdr.WriteString(clientID)
	hdr.Write(body)

	var frame bytes.Buffer
	_ = binary.Write(&frame, binary.BigEndian, int32(hdr.Len()))
	frame.Write(hdr.Bytes())
	_, err := w.Write(frame.Bytes())
	return err
}

func readKafkaFrame(r io.Reader) ([]byte, error) {
	var size int32
	if err := binary.Read(r, binary.BigEndian, &size); err != nil {
		return nil, err
	}
	if size < 4 || size > maxOutput {
		return nil, fmt.Errorf("invalid kafka frame size %d", size)
	}
	buf := make([]byte, size)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	// Strip 4-byte correlation ID prefix.
	return buf[4:], nil
}

func kafkaMetadata(conn net.Conn, topic string) (string, error) {
	var body bytes.Buffer
	if topic == "" {
		_ = binary.Write(&body, binary.BigEndian, int32(0)) // all topics
	} else {
		_ = binary.Write(&body, binary.BigEndian, int32(1))
		_ = binary.Write(&body, binary.BigEndian, int16(len(topic)))
		body.WriteString(topic)
	}
	if err := writeKafkaFrame(conn, 3, 0, 1, "reva", body.Bytes()); err != nil {
		return "", err
	}
	resp, err := readKafkaFrame(conn)
	if err != nil {
		return "", err
	}
	r := bytes.NewReader(resp)
	var brokerCount int32
	if err := binary.Read(r, binary.BigEndian, &brokerCount); err != nil {
		return "", err
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Brokers (%d):\n", brokerCount)
	for i := int32(0); i < brokerCount; i++ {
		var nodeID int32
		var hostLen int16
		_ = binary.Read(r, binary.BigEndian, &nodeID)
		_ = binary.Read(r, binary.BigEndian, &hostLen)
		host := make([]byte, max(0, int(hostLen)))
		_, _ = io.ReadFull(r, host)
		var port int32
		_ = binary.Read(r, binary.BigEndian, &port)
		fmt.Fprintf(&out, "  - node=%d %s:%d\n", nodeID, string(host), port)
	}
	var topicCount int32
	if err := binary.Read(r, binary.BigEndian, &topicCount); err == nil {
		fmt.Fprintf(&out, "Topics (%d):\n", topicCount)
		for i := int32(0); i < topicCount; i++ {
			var errCode, nameLen int16
			_ = binary.Read(r, binary.BigEndian, &errCode)
			_ = binary.Read(r, binary.BigEndian, &nameLen)
			name := make([]byte, max(0, int(nameLen)))
			_, _ = io.ReadFull(r, name)
			var partCount int32
			_ = binary.Read(r, binary.BigEndian, &partCount)
			fmt.Fprintf(&out, "  - %s (partitions=%d, err=%d)\n", string(name), partCount, errCode)
			// Skip partition details
			for p := int32(0); p < partCount; p++ {
				var pErr int16
				var pID, leader, repLen, isrLen int32
				_ = binary.Read(r, binary.BigEndian, &pErr)
				_ = binary.Read(r, binary.BigEndian, &pID)
				_ = binary.Read(r, binary.BigEndian, &leader)
				_ = binary.Read(r, binary.BigEndian, &repLen)
				_, _ = io.CopyN(io.Discard, r, int64(max(0, int(repLen)))*4)
				_ = binary.Read(r, binary.BigEndian, &isrLen)
				_, _ = io.CopyN(io.Discard, r, int64(max(0, int(isrLen)))*4)
			}
		}
	}
	return strings.TrimSpace(out.String()), nil
}

func kafkaProduce(conn net.Conn, topic, payload string) (string, error) {
	// ProduceRequest v0: required_acks(int16), timeout(int32), topics([topic, partitions([partition, message_set])])
	var body bytes.Buffer
	_ = binary.Write(&body, binary.BigEndian, int16(1))    // acks=1
	_ = binary.Write(&body, binary.BigEndian, int32(5000)) // timeout ms
	_ = binary.Write(&body, binary.BigEndian, int32(1))    // 1 topic
	_ = binary.Write(&body, binary.BigEndian, int16(len(topic)))
	body.WriteString(topic)
	_ = binary.Write(&body, binary.BigEndian, int32(1)) // 1 partition
	_ = binary.Write(&body, binary.BigEndian, int32(0)) // partition 0
	// Simple v0 message bytes payload
	_ = binary.Write(&body, binary.BigEndian, int32(len(payload)))
	body.WriteString(payload)

	if err := writeKafkaFrame(conn, 0, 0, 2, "reva", body.Bytes()); err != nil {
		return "", err
	}
	resp, err := readKafkaFrame(conn)
	if err != nil {
		return "", err
	}
	r := bytes.NewReader(resp)
	var tCount int32
	if err := binary.Read(r, binary.BigEndian, &tCount); err != nil {
		return "", err
	}
	var out strings.Builder
	for i := int32(0); i < tCount; i++ {
		var nameLen int16
		_ = binary.Read(r, binary.BigEndian, &nameLen)
		name := make([]byte, max(0, int(nameLen)))
		_, _ = io.ReadFull(r, name)
		var pCount int32
		_ = binary.Read(r, binary.BigEndian, &pCount)
		for p := int32(0); p < pCount; p++ {
			var part int32
			var errCode int16
			var offset int64
			_ = binary.Read(r, binary.BigEndian, &part)
			_ = binary.Read(r, binary.BigEndian, &errCode)
			_ = binary.Read(r, binary.BigEndian, &offset)
			fmt.Fprintf(&out, "Produced to %s[%d] offset=%d err=%d\n", string(name), part, offset, errCode)
		}
	}
	return strings.TrimSpace(out.String()), nil
}

func kafkaFetch(conn net.Conn, topic string) (string, error) {
	// FetchRequest v0: replica_id(int32), max_wait(int32), min_bytes(int32), topics([topic, partitions([partition, offset, max_bytes])])
	var body bytes.Buffer
	_ = binary.Write(&body, binary.BigEndian, int32(-1))
	_ = binary.Write(&body, binary.BigEndian, int32(1000))
	_ = binary.Write(&body, binary.BigEndian, int32(1))
	_ = binary.Write(&body, binary.BigEndian, int32(1))
	_ = binary.Write(&body, binary.BigEndian, int16(len(topic)))
	body.WriteString(topic)
	_ = binary.Write(&body, binary.BigEndian, int32(1))
	_ = binary.Write(&body, binary.BigEndian, int32(0))     // partition 0
	_ = binary.Write(&body, binary.BigEndian, int64(0))     // offset 0
	_ = binary.Write(&body, binary.BigEndian, int32(65536)) // max bytes

	if err := writeKafkaFrame(conn, 1, 0, 3, "reva", body.Bytes()); err != nil {
		return "", err
	}
	resp, err := readKafkaFrame(conn)
	if err != nil {
		return "", err
	}
	r := bytes.NewReader(resp)
	var tCount int32
	if err := binary.Read(r, binary.BigEndian, &tCount); err != nil {
		return "", err
	}
	var out strings.Builder
	for i := int32(0); i < tCount; i++ {
		var nameLen int16
		_ = binary.Read(r, binary.BigEndian, &nameLen)
		name := make([]byte, max(0, int(nameLen)))
		_, _ = io.ReadFull(r, name)
		var pCount int32
		_ = binary.Read(r, binary.BigEndian, &pCount)
		for p := int32(0); p < pCount; p++ {
			var part int32
			var errCode int16
			var hw int64
			var msgLen int32
			_ = binary.Read(r, binary.BigEndian, &part)
			_ = binary.Read(r, binary.BigEndian, &errCode)
			_ = binary.Read(r, binary.BigEndian, &hw)
			_ = binary.Read(r, binary.BigEndian, &msgLen)
			data := make([]byte, max(0, int(msgLen)))
			_, _ = io.ReadFull(r, data)
			fmt.Fprintf(&out, "%s[%d] hw=%d err=%d:\n%s\n", string(name), part, hw, errCode, string(data))
		}
	}
	return strings.TrimSpace(out.String()), nil
}
