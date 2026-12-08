package importer

import (
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
)

const sampleJMX = `<?xml version="1.0" encoding="UTF-8"?>
<jmeterTestPlan version="1.2" properties="5.0" jmeter="5.6.3">
  <hashTree>
    <TestPlan guiclass="TestPlanGui" testclass="TestPlan" testname="Orders API" enabled="true">
      <elementProp name="TestPlan.user_defined_variables" elementType="Arguments">
        <collectionProp name="Arguments.arguments">
          <elementProp name="host" elementType="Argument">
            <stringProp name="Argument.name">host</stringProp>
            <stringProp name="Argument.value">api.orders.test</stringProp>
          </elementProp>
        </collectionProp>
      </elementProp>
    </TestPlan>
    <hashTree>
      <ThreadGroup guiclass="ThreadGroupGui" testclass="ThreadGroup" testname="TG" enabled="true">
        <stringProp name="ThreadGroup.num_threads">5</stringProp>
        <elementProp name="ThreadGroup.main_controller" elementType="LoopController">
          <intProp name="LoopController.loops">2</intProp>
        </elementProp>
      </ThreadGroup>
      <hashTree>
        <HeaderManager guiclass="HeaderPanel" testclass="HeaderManager" testname="Global Headers" enabled="true">
          <collectionProp name="HeaderManager.headers">
            <elementProp name="X-Client" elementType="Header">
              <stringProp name="Header.name">X-Client</stringProp>
              <stringProp name="Header.value">jmeter</stringProp>
            </elementProp>
          </collectionProp>
        </HeaderManager>
        <hashTree/>
        <HTTPSamplerProxy guiclass="HttpTestSampleGui" testclass="HTTPSamplerProxy" testname="List Orders" enabled="true">
          <stringProp name="HTTPSampler.protocol">https</stringProp>
          <stringProp name="HTTPSampler.domain">${host}</stringProp>
          <stringProp name="HTTPSampler.path">/v1/orders?status=open</stringProp>
          <stringProp name="HTTPSampler.method">GET</stringProp>
        </HTTPSamplerProxy>
        <hashTree/>
        <HTTPSamplerProxy guiclass="HttpTestSampleGui" testclass="HTTPSamplerProxy" testname="Create Order" enabled="true">
          <boolProp name="HTTPSampler.postBodyRaw">true</boolProp>
          <elementProp name="HTTPsampler.Arguments" elementType="Arguments">
            <collectionProp name="Arguments.arguments">
              <elementProp name="" elementType="HTTPArgument">
                <stringProp name="Argument.value">{"item":"book"}</stringProp>
              </elementProp>
            </collectionProp>
          </elementProp>
          <stringProp name="HTTPSampler.protocol">https</stringProp>
          <stringProp name="HTTPSampler.domain">${host}</stringProp>
          <stringProp name="HTTPSampler.path">/v1/orders</stringProp>
          <stringProp name="HTTPSampler.method">POST</stringProp>
        </HTTPSamplerProxy>
        <hashTree>
          <ResponseAssertion guiclass="AssertionGui" testclass="ResponseAssertion" testname="201" enabled="true">
            <collectionProp name="Asserion.test_strings">
              <stringProp name="0">201</stringProp>
            </collectionProp>
            <stringProp name="Assertion.test_field">Assertion.response_code</stringProp>
            <intProp name="Assertion.test_type">8</intProp>
          </ResponseAssertion>
          <hashTree/>
        </hashTree>
      </hashTree>
    </hashTree>
  </hashTree>
</jmeterTestPlan>`

func TestImportJMXCollection(t *testing.T) {
	if got := Detect(sampleJMX); got != KindJMX {
		t.Fatalf("Detect = %q, want %q", got, KindJMX)
	}
	res, err := Parse(sampleJMX)
	if err != nil {
		t.Fatalf("Parse JMX: %v", err)
	}
	if res.Kind != KindJMX || res.Collection == nil {
		t.Fatalf("unexpected result: %+v", res)
	}
	col := res.Collection
	if col.Name != "Orders API" {
		t.Fatalf("col.Name = %q, want Orders API", col.Name)
	}
	if len(col.Variables) != 1 || col.Variables[0].Key != "host" || col.Variables[0].Value != "api.orders.test" {
		t.Fatalf("variables = %+v", col.Variables)
	}
	if len(col.Items) != 2 {
		t.Fatalf("items len = %d, want 2", len(col.Items))
	}
	req1 := col.Items[0].Request
	if req1.Method != model.MethodGet || req1.URL != "https://{{host}}/v1/orders" || len(req1.Params) != 1 || req1.Params[0].Key != "status" {
		t.Fatalf("req1 = %+v", req1)
	}
	if len(req1.Headers) != 1 || req1.Headers[0].Key != "X-Client" {
		t.Fatalf("req1 global headers missing: %+v", req1.Headers)
	}
	req2 := col.Items[1].Request
	if req2.Method != model.MethodPost || req2.Body.Mode != model.BodyJSON || !strings.Contains(req2.Body.Text, `"book"`) {
		t.Fatalf("req2 = %+v", req2)
	}
	// Assertion was omitted when converting to a Collection -> expect metadata_omitted warning.
	foundWarn := false
	for _, w := range res.Warnings {
		if w.Code == "metadata_omitted" {
			foundWarn = true
		}
	}
	if !foundWarn {
		t.Fatalf("expected metadata_omitted warning, got %+v", res.Warnings)
	}
}

func TestImportInvalidJMX(t *testing.T) {
	bad := `<jmeterTestPlan><hashTree><TestPlan testname="Empty"/></hashTree></jmeterTestPlan>`
	if _, err := Parse(bad); err == nil {
		t.Fatal("expected error for JMX without HTTP samplers")
	}
}
