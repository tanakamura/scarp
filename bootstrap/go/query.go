// scarpc refs, stmt and debug: questions about a program (docs/user_guide/query.md), answered from its
// files.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"scarpc/query"
	"strings"
)

// questionUsage is the usage of each question command.
var questionUsage = map[string]string{
	"refs":  "scarpc refs [--json] [--limit N] ENTRY NAME|FILE:LINE[:COL]",
	"stmt":  "scarpc stmt [--json] [--context N] [--before N] [--after N] ENTRY FILE:LINE[:COL]",
	"debug": "scarpc debug [--json] ENTRY backtrace|values|locate|instructions --binary B [--core C | --pid P] [--limit N] [--frame N] [--address A] [--function F] [--offset N] [--text-offset N] [--at FILE:LINE[:COL]]",
}

// questionSettings lists the --options each question takes; they become the request's settings.
var questionSettings = map[string][]string{
	"refs":         {"limit", "width"},
	"stmt":         {"context", "before", "after"},
	"backtrace":    {"binary", "core", "pid", "limit"},
	"values":       {"binary", "core", "pid", "frame", "at"},
	"locate":       {"binary", "core", "pid", "address", "function", "offset", "text-offset"},
	"instructions": {"binary", "core", "pid", "limit", "at"},
}

// questionCommand runs `scarpc refs|stmt|debug ...`: one request on the program of ENTRY.
func questionCommand(command string, args []string) (int, error) {
	usage := fmt.Errorf("usage: %s", questionUsage[command])
	asJSON := false
	var positional []string
	options := map[string]string{}
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--json":
			asJSON = true
		case strings.HasPrefix(arg, "--"):
			if i+1 >= len(args) {
				return 2, usage
			}
			options[arg[2:]] = args[i+1]
			i++
		default:
			positional = append(positional, arg)
		}
	}
	op := command
	if command == "debug" && len(positional) == 2 {
		op = positional[1] // scarpc debug ENTRY OP
	}
	allowed, known := questionSettings[op]
	if len(positional) != 2 || !known {
		return 2, usage
	}
	request := map[string]any{"op": op}
	if command != "debug" {
		request["subject"] = positional[1]
	}
	for name, value := range options {
		found := false
		for _, a := range allowed {
			found = found || a == name
		}
		if !found {
			return 2, fmt.Errorf("%s takes no --%s; %s", op, name, usage)
		}
		key := strings.ReplaceAll(name, "-", "_")
		if name == "at" {
			key = "subject"
		}
		request[key] = value
	}
	cwd, _ := os.Getwd()
	var response query.Response
	q, err := query.NewQuery(cwd, positional[0])
	if err == nil {
		response = q.Run(request)
	} else {
		response = query.Response{Error: err.Error()}
	}
	text := renderResponse(response)
	if asJSON {
		reply, _ := json.Marshal(response)
		var fields map[string]any
		json.Unmarshal(reply, &fields)
		fields["text"] = text
		out, _ := json.Marshal(fields)
		writeAll(os.Stdout, string(out)+"\n")
	} else {
		writeAll(os.Stdout, text)
	}
	if response.Error != "" {
		return 1, nil
	}
	for _, result := range response.Results {
		if ok, _ := result["ok"].(bool); !ok {
			return 1, nil
		}
	}
	return 0, nil
}

// renderResponse prints a reply as compact text for an agent to read.
func renderResponse(r query.Response) string {
	var b strings.Builder
	if r.Error != "" {
		fmt.Fprintf(&b, "error: %s\n", r.Error)
		return b.String()
	}
	// The results go through JSON so that they render the same as a --json reply reads.
	data, _ := json.Marshal(r.Results)
	var results []map[string]any
	json.Unmarshal(data, &results)
	for _, result := range results {
		op, _ := result["op"].(string)
		if ok, _ := result["ok"].(bool); !ok {
			fmt.Fprintf(&b, "%s FAILED %v: %v\n", op, result["code"], result["message"])
			continue
		}
		switch {
		case result["values"] != nil:
			renderValues(&b, op, result)
		case result["frames"] != nil:
			renderBacktrace(&b, op, result)
		case result["origins"] != nil:
			renderLocate(&b, op, result)
		case result["instructions"] != nil:
			renderInstructions(&b, op, result)
		case result["text"] != nil:
			heading := ""
			if result["count"] != nil {
				heading = fmt.Sprintf(", statement %v of %v", int(result["index"].(float64))+1, result["count"])
			}
			if result["type"] != nil {
				heading += fmt.Sprintf(", type %v", result["type"])
			}
			fmt.Fprintf(&b, "%s %v %v%s\n%v\n", op, result["at"], result["kind"], heading, result["text"])
		case result["found"] != nil:
			found, _ := result["found"].([]any)
			if total, ok := result["total"]; ok {
				fmt.Fprintf(&b, "%s: %d shown of %v found (raise --limit N)\n", op, len(found), total)
			} else {
				fmt.Fprintf(&b, "%s: %d found\n", op, len(found))
			}
			for _, f := range found {
				m := f.(map[string]any)
				decl := ""
				if m["decl"] != nil {
					decl = fmt.Sprintf(" in %v", m["decl"])
				}
				fmt.Fprintf(&b, "  %v %v%s  %v\n", m["at"], m["kind"], decl, m["text"])
			}
		default:
			fmt.Fprintf(&b, "%s ok\n", op)
		}
	}
	return b.String()
}

// codeAt names a code position: the function and offset, and the address in a binary.
func codeAt(m map[string]any) string {
	at := fmt.Sprintf(".text+0x%x", int(m["text_offset"].(float64)))
	if m["function"] != nil {
		at = fmt.Sprintf("%v+0x%x", m["function"], int(m["function_offset"].(float64)))
	}
	if m["inlined"] != nil {
		at += fmt.Sprintf(" [inlined %v]", m["inlined"])
	}
	if m["address"] != nil {
		at = fmt.Sprintf("%v %s", m["address"], at)
	}
	return at
}

func originText(o map[string]any) string {
	if o["at"] == nil {
		return fmt.Sprintf("(%v)", o["role"])
	}
	text := fmt.Sprintf("%v %v %v", o["at"], o["kind"], o["role"])
	if o["context"] != nil {
		text += fmt.Sprintf(" context %v", o["context"])
	}
	if o["text"] != nil {
		text += fmt.Sprintf("  %v", o["text"])
	}
	return text
}

func renderLocate(b *strings.Builder, op string, r map[string]any) {
	fmt.Fprintf(b, "%s %s: %v\n", op, codeAt(r), r["instruction"])
	for _, o := range r["origins"].([]any) {
		fmt.Fprintf(b, "  from %s\n", originText(o.(map[string]any)))
	}
	frame, ok := r["frame"].(map[string]any)
	if !ok {
		return
	}
	fmt.Fprintf(b, "  frame: CFA %v, return address %v, caller rbp %v, caller rsp %v\n",
		frame["cfa"], frame["return_address"], frame["caller_rbp"], frame["caller_rsp"])
	locals, _ := frame["locals"].([]any)
	hidden := 0
	for _, l := range locals {
		m := l.(map[string]any)
		if m["in_scope"] != true {
			hidden++
			continue
		}
		fmt.Fprintf(b, "  local %v:%v %v (%v bytes) %v\n", m["name"], m["type"], m["location"], m["size"], m["at"])
	}
	if hidden > 0 {
		fmt.Fprintf(b, "  (%d locals out of scope; --json lists them)\n", hidden)
	}
}

func renderValues(b *strings.Builder, op string, r map[string]any) {
	fmt.Fprintf(b, "%s frame #%v %s: %v, in %v\n", op, r["frame"], codeAt(r), r["instruction"], r["scope"])
	list := r["values"].([]any)
	if len(list) == 0 {
		b.WriteString("  no results held here (a caller keeps only what it stored in its frame)\n")
	}
	for _, x := range list {
		m := x.(map[string]any)
		value := m["value"]
		switch {
		case m["address"] != nil:
			value = fmt.Sprintf("at %v", m["address"])
		case m["unreadable"] == true:
			value = "(not in the core)"
		}
		fmt.Fprintf(b, "  %v %v %v = %v  (%v, %v)\n", m["at"], m["kind"], m["text"], value, m["type"], m["location"])
	}
}

func renderBacktrace(b *strings.Builder, op string, r map[string]any) {
	frames := r["frames"].([]any)
	fmt.Fprintf(b, "%s: %d frames\n", op, len(frames))
	for n, f := range frames {
		m := f.(map[string]any)
		origin := ""
		if origins, ok := m["origins"].([]any); ok && len(origins) > 0 {
			origin = "  # " + originText(origins[0].(map[string]any))
		}
		fmt.Fprintf(b, "  #%d %s  %v%s\n", n, codeAt(m), m["instruction"], origin)
		locals, _ := m["locals"].([]any)
		var visible []string
		for _, l := range locals {
			if l := l.(map[string]any); l["in_scope"] == true {
				visible = append(visible, fmt.Sprintf("%v:%v @%v", l["name"], l["type"], l["address"]))
			}
		}
		if len(visible) > 0 {
			fmt.Fprintf(b, "     locals %s\n", strings.Join(visible, ", "))
		}
	}
	if r["truncated"] == true {
		b.WriteString("  ... (raise \"limit\")\n")
	}
	if r["outside"] != nil {
		fmt.Fprintf(b, "  then %v, outside the program's code\n", r["outside"])
	}
	if r["stopped"] != nil {
		fmt.Fprintf(b, "  stopped: %v\n", r["stopped"])
	}
}

func renderInstructions(b *strings.Builder, op string, r map[string]any) {
	list := r["instructions"].([]any)
	count := fmt.Sprintf("%d", len(list))
	if r["total"] != nil {
		count = fmt.Sprintf("%d of %v (raise \"limit\")", len(list), r["total"])
	}
	fmt.Fprintf(b, "%s %v: %s instructions\n", op, r["at"], count)
	for _, x := range list {
		m := x.(map[string]any)
		fmt.Fprintf(b, "  %s  %v  # %s\n", codeAt(m), m["instruction"], originText(m))
	}
	if fates, ok := r["fates"].([]any); ok {
		for _, f := range fates {
			fmt.Fprintf(b, "  no instructions: %v\n", f)
		}
	}
}
