package shareexport

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
)

func renderJMX(name string, flow []flowRequest) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<jmeterTestPlan version="1.2" properties="5.0" jmeter="5.6.3">` + "\n")
	b.WriteString("  <hashTree>\n")
	fmt.Fprintf(&b, `    <TestPlan guiclass="TestPlanGui" testclass="TestPlan" testname="%s" enabled="true">`+"\n", jmxEsc(name))
	b.WriteString(`      <boolProp name="TestPlan.functional_mode">false</boolProp>` + "\n")
	b.WriteString(`      <boolProp name="TestPlan.serialize_threadgroups">false</boolProp>` + "\n")
	b.WriteString(`      <elementProp name="TestPlan.user_defined_variables" elementType="Arguments" guiclass="ArgumentsPanel" testclass="Arguments" testname="User Defined Variables" enabled="true">` + "\n")
	b.WriteString(`        <collectionProp name="Arguments.arguments"/>` + "\n")
	b.WriteString("      </elementProp>\n")
	b.WriteString("    </TestPlan>\n")
	b.WriteString("    <hashTree>\n")
	b.WriteString(`      <ThreadGroup guiclass="ThreadGroupGui" testclass="ThreadGroup" testname="Thread Group" enabled="true">` + "\n")
	b.WriteString(`        <stringProp name="ThreadGroup.on_sample_error">continue</stringProp>` + "\n")
	b.WriteString(`        <elementProp name="ThreadGroup.main_controller" elementType="LoopController" guiclass="LoopControlPanel" testclass="LoopController" testname="Loop Controller" enabled="true">` + "\n")
	b.WriteString(`          <boolProp name="LoopController.continue_forever">false</boolProp>` + "\n")
	b.WriteString(`          <intProp name="LoopController.loops">1</intProp>` + "\n")
	b.WriteString("        </elementProp>\n")
	b.WriteString(`        <stringProp name="ThreadGroup.num_threads">1</stringProp>` + "\n")
	b.WriteString(`        <stringProp name="ThreadGroup.ramp_time">1</stringProp>` + "\n")
	b.WriteString(`        <boolProp name="ThreadGroup.scheduler">false</boolProp>` + "\n")
	b.WriteString("      </ThreadGroup>\n")
	b.WriteString("      <hashTree>\n")

	for _, step := range flow {
		stepName := fmt.Sprintf("Request %d", step.Ordinal)
		hasBody := step.Body != ""
		fmt.Fprintf(&b, `        <HTTPSamplerProxy guiclass="HttpTestSampleGui" testclass="HTTPSamplerProxy" testname="%s" enabled="true">`+"\n", jmxEsc(stepName))
		if hasBody {
			b.WriteString(`          <boolProp name="HTTPSampler.postBodyRaw">true</boolProp>` + "\n")
		}
		b.WriteString(`          <elementProp name="HTTPsampler.Arguments" elementType="Arguments" guiclass="HTTPArgumentsPanel" testclass="Arguments" enabled="true">` + "\n")
		b.WriteString(`            <collectionProp name="Arguments.arguments">` + "\n")
		if hasBody {
			b.WriteString(`              <elementProp name="" elementType="HTTPArgument">` + "\n")
			b.WriteString(`                <boolProp name="HTTPArgument.always_encode">false</boolProp>` + "\n")
			fmt.Fprintf(&b, `                <stringProp name="Argument.value">%s</stringProp>`+"\n", jmxEsc(toJMeterSlot(step.Body)))
			b.WriteString(`                <stringProp name="Argument.metadata">=</stringProp>` + "\n")
			b.WriteString("              </elementProp>\n")
		} else {
			for _, q := range step.Query {
				fmt.Fprintf(&b, `              <elementProp name="%s" elementType="HTTPArgument">`+"\n", jmxEsc(q.Key))
				fmt.Fprintf(&b, `                <stringProp name="Argument.name">%s</stringProp>`+"\n", jmxEsc(q.Key))
				fmt.Fprintf(&b, `                <stringProp name="Argument.value">%s</stringProp>`+"\n", jmxEsc(toJMeterSlot(q.Value)))
				b.WriteString(`                <stringProp name="Argument.metadata">=</stringProp>` + "\n")
				b.WriteString("              </elementProp>\n")
			}
		}
		b.WriteString("            </collectionProp>\n          </elementProp>\n")
		b.WriteString(`          <stringProp name="HTTPSampler.protocol"></stringProp>` + "\n")
		b.WriteString(`          <stringProp name="HTTPSampler.domain"></stringProp>` + "\n")
		b.WriteString(`          <stringProp name="HTTPSampler.port"></stringProp>` + "\n")
		fmt.Fprintf(&b, `          <stringProp name="HTTPSampler.path">%s</stringProp>`+"\n", jmxEsc(toJMeterSlot(step.URL)))
		fmt.Fprintf(&b, `          <stringProp name="HTTPSampler.method">%s</stringProp>`+"\n", jmxEsc(string(step.Method)))
		b.WriteString(`          <boolProp name="HTTPSampler.follow_redirects">true</boolProp>` + "\n")
		b.WriteString(`          <boolProp name="HTTPSampler.use_keepalive">true</boolProp>` + "\n")
		b.WriteString("        </HTTPSamplerProxy>\n")
		b.WriteString("        <hashTree>\n")
		if len(step.Headers) > 0 {
			b.WriteString(`          <HeaderManager guiclass="HeaderPanel" testclass="HeaderManager" testname="HTTP Header Manager" enabled="true">` + "\n")
			b.WriteString(`            <collectionProp name="HeaderManager.headers">` + "\n")
			for _, h := range step.Headers {
				fmt.Fprintf(&b, `              <elementProp name="%s" elementType="Header">`+"\n", jmxEsc(h.Key))
				fmt.Fprintf(&b, `                <stringProp name="Header.name">%s</stringProp>`+"\n", jmxEsc(h.Key))
				fmt.Fprintf(&b, `                <stringProp name="Header.value">%s</stringProp>`+"\n", jmxEsc(toJMeterSlot(h.Value)))
				b.WriteString("              </elementProp>\n")
			}
			b.WriteString("            </collectionProp>\n          </HeaderManager>\n          <hashTree/>\n")
		}
		b.WriteString("        </hashTree>\n")
	}

	b.WriteString("      </hashTree>\n    </hashTree>\n  </hashTree>\n</jmeterTestPlan>")
	return []byte(b.String())
}

func toJMeterSlot(s string) string {
	s = strings.ReplaceAll(s, "{{", "${")
	return strings.ReplaceAll(s, "}}", "}")
}

func jmxEsc(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}
