package plugineew

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/jeanhua/AniaBot/common/pluginconfig"
)

func TestConfigSchema(t *testing.T) {
	p := NewPlugin()
	schema := p.ConfigSchema()

	if err := pluginconfig.RegisterStruct(schema); err != nil {
		t.Fatalf("RegisterStruct failed: %v", err)
	}

	fields := pluginconfig.Fields()
	foundEEW := false
	for _, f := range fields {
		if f.Key == "plugin.eew.enable" {
			foundEEW = true
			if f.Default != true {
				t.Errorf("expected default true for plugin.eew.enable, got %v", f.Default)
			}
		}
	}

	if !foundEEW {
		t.Errorf("plugin.eew.enable configuration field not found in registered fields")
	}
}

func TestGetWSURL(t *testing.T) {
	p := NewPlugin()

	tests := []struct {
		source   string
		expected string
	}{
		{"sc_eew", "wss://ws-api.wolfx.jp/sc_eew"},
		{"cenc_eew", "wss://ws-api.wolfx.jp/cenc_eew"},
		{"jma_eew", "wss://ws-api.wolfx.jp/jma_eew"},
		{"fj_eew", "wss://ws-api.wolfx.jp/fj_eew"},
		{"cq_eew", "wss://ws-api.wolfx.jp/cq_eew"},
		{"all_eew", "wss://ws-api.wolfx.jp/all_eew"},
		{"unknown", "wss://ws-api.wolfx.jp/sc_eew"},
	}

	for _, tc := range tests {
		got := p.getWSURL(tc.source)
		if got != tc.expected {
			t.Errorf("getWSURL(%s) = %s, expected %s", tc.source, got, tc.expected)
		}
	}
}

func TestEEWEventParsing(t *testing.T) {
	rawJSON := `{
		"type": "sc_eew",
		"ID": 12345,
		"EventID": "SC2026072801",
		"ReportNum": 1,
		"ReportTime": "2026-07-28 11:30:00",
		"OriginTime": "2026-07-28 11:29:55",
		"HypoCenter": "四川宜宾市高县",
		"Latitude": 28.51,
		"Longitude": 104.67,
		"Magunitude": 3.8,
		"MaxIntensity": 5,
		"isFinal": false
	}`

	var event EEWEvent
	if err := json.Unmarshal([]byte(rawJSON), &event); err != nil {
		t.Fatalf("Unmarshal EEWEvent error: %v", err)
	}

	if event.EventID != "SC2026072801" {
		t.Errorf("expected EventID SC2026072801, got %s", event.EventID)
	}

	if event.GetMagnitude() != 3.8 {
		t.Errorf("expected magnitude 3.8, got %f", event.GetMagnitude())
	}

	if event.GetLocation() != "四川宜宾市高县" {
		t.Errorf("expected location 四川宜宾市高县, got %s", event.GetLocation())
	}

	if event.GetMaxIntensityStr() != "5 度" {
		t.Errorf("expected max intensity 5 度, got %s", event.GetMaxIntensityStr())
	}
	if event.GetCoordinateStr() != "28.51°N, 104.67°E" {
		t.Errorf("expected coordinate 28.51°N, 104.67°E, got %s", event.GetCoordinateStr())
	}
}

func TestDepthParsing(t *testing.T) {
	d0 := 0.0
	dNeg := -5.0
	dPos := 12.3

	tests := []struct {
		event    EEWEvent
		expected string
	}{
		{EEWEvent{Depth: nil}, "不明"},
		{EEWEvent{Depth: &d0}, "不明"},
		{EEWEvent{Depth: &dNeg}, "不明"},
		{EEWEvent{Depth: &dPos}, "12.3 km"},
	}

	for i, tc := range tests {
		got := tc.event.GetDepthStr()
		if got != tc.expected {
			t.Errorf("test %d: expected %s, got %s", i, tc.expected, got)
		}
	}

	cencTests := []struct {
		item     CENCEQItem
		expected string
	}{
		{CENCEQItem{Depth: ""}, "不明"},
		{CENCEQItem{Depth: "0"}, "不明"},
		{CENCEQItem{Depth: "0.0"}, "不明"},
		{CENCEQItem{Depth: "0 km"}, "不明"},
		{CENCEQItem{Depth: "-10"}, "不明"},
		{CENCEQItem{Depth: "未知"}, "不明"},
		{CENCEQItem{Depth: "10"}, "10 km"},
		{CENCEQItem{Depth: "15.5 km"}, "15.5 km"},
	}

	for i, tc := range cencTests {
		got := tc.item.GetDepthStr()
		if got != tc.expected {
			t.Errorf("cencTest %d: expected %s, got %s", i, tc.expected, got)
		}
	}
}

func TestWeatherRankParsing(t *testing.T) {
	rawJSON := `{
		"202607281100": {
			"tempRank": [
				{"province": "四川", "city": "成都", "value": "35.2 ℃"}
			],
			"rainRank": [],
			"windSRank": []
		}
	}`

	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal([]byte(rawJSON), &rawMap); err != nil {
		t.Fatalf("Unmarshal weather rank rawMap error: %v", err)
	}

	if _, ok := rawMap["202607281100"]; !ok {
		t.Fatalf("expected key 202607281100 in map")
	}

	var hourRank WeatherHourRank
	if err := json.Unmarshal(rawMap["202607281100"], &hourRank); err != nil {
		t.Fatalf("Unmarshal WeatherHourRank error: %v", err)
	}

	if len(hourRank.TempRank) != 1 || hourRank.TempRank[0].City != "成都" {
		t.Errorf("expected tempRank item for 成都, got %v", hourRank.TempRank)
	}
}

func TestWSDial(t *testing.T) {
	p := NewPlugin()
	urlStr := p.getWSURL("cenc_eew")
	t.Logf("Testing dial to %s", urlStr)

	dialer := websocket.Dialer{
		Proxy:            http.ProxyFromEnvironment,
		HandshakeTimeout: 15 * time.Second,
	}

	header := make(http.Header)
	header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36")
	header.Set("Origin", "https://wolfx.jp")
	header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")

	conn, resp, err := dialer.Dial(urlStr, header)
	if err != nil {
		if resp != nil {
			t.Logf("Dial returned status %s (%d): %v", resp.Status, resp.StatusCode, err)
		} else {
			t.Logf("Dial failed: %v", err)
		}
		return
	}
	defer conn.Close()
	t.Logf("Successfully connected to %s", urlStr)
}

func TestLocalCalc(t *testing.T) {
	// 成都 (30.6586, 104.0648) 到 宜宾 (28.51, 104.67)
	dist := CalcDistance(30.6586, 104.0648, 28.51, 104.67)
	if dist < 240 || dist > 260 {
		t.Errorf("expected distance between Chengdu and Yibin around 245 km, got %f", dist)
	}

	// 5.0 级地震，距离 200 km，深度 10 km
	intensity := CalcLocalIntensity(5.0, 200, 10)
	if intensity < 1.5 || intensity > 3.0 {
		t.Errorf("expected local intensity around 2.1, got %f", intensity)
	}

	desc := GetIntensityDesc(intensity)
	if desc != "轻微有感" {
		t.Errorf("expected description 轻微有感, got %s", desc)
	}

	// 近距离大震
	strongInt := CalcLocalIntensity(7.0, 20, 10)
	if strongInt < 7.0 {
		t.Errorf("expected strong local intensity >= 7.0, got %f", strongInt)
	}
	if GetIntensityDesc(strongInt) != "破坏性震感" {
		t.Errorf("expected description 破坏性震感, got %s", GetIntensityDesc(strongInt))
	}
}

func TestEEWEventExpiration(t *testing.T) {
	now := time.Date(2027, 1, 1, 4, 56, 28, 0, time.Local)
	maxAge := 10 * time.Minute

	// 1. 正常实时预警：发震与发报均在时限内
	fresh := EEWEvent{
		EventID:    "202701010456.0001_1",
		OriginTime: "2027-01-01 04:56:20",
		ReportTime: "2027-01-01 04:56:27",
	}
	if expired, reason, _ := fresh.IsExpired(now, maxAge); expired {
		t.Errorf("expected fresh event not expired, got reason=%s", reason)
	}
	if got := fresh.GetEventTime().Format("2006-01-02 15:04:05"); got != "2027-01-01 04:56:20" {
		t.Errorf("expected GetEventTime to prefer earlier OriginTime, got %s", got)
	}

	// 2. 上游补发/迟发场景：OriginTime 已过去 18 分钟，但 ReportTime 为当前时间
	delayed := EEWEvent{
		EventID:    "202701010437.0001_1",
		OriginTime: "2027-01-01 04:37:58",
		ReportTime: "2027-01-01 04:56:27",
	}
	expired, reason, _ := delayed.IsExpired(now, maxAge)
	if !expired || reason != "origin_time" {
		t.Errorf("expected delayed event expired by origin_time, got expired=%v reason=%s", expired, reason)
	}

	// 3. 仅 ReportTime 且已过期
	reportOnlyExpired := EEWEvent{
		EventID:    "SC_TEST",
		ReportTime: "2027-01-01 04:30:00",
	}
	expired, reason, _ = reportOnlyExpired.IsExpired(now, maxAge)
	if !expired || reason != "report_time" {
		t.Errorf("expected report-only event expired by report_time, got expired=%v reason=%s", expired, reason)
	}

	// 4. 缺失时间字段，回退 EventID 前缀判定过期
	idOnlyExpired := EEWEvent{
		EventID: "202701010437.0001_1",
	}
	expired, reason, _ = idOnlyExpired.IsExpired(now, maxAge)
	if !expired || reason != "event_id" {
		t.Errorf("expected event_id fallback expired, got expired=%v reason=%s", expired, reason)
	}

	// 5. 完全无法解析时间
	unparseable := EEWEvent{
		EventID: "INVALID",
	}
	expired, reason, _ = unparseable.IsExpired(now, maxAge)
	if !expired || reason != "unparseable" {
		t.Errorf("expected unparseable event to be rejected, got expired=%v reason=%s", expired, reason)
	}
}
