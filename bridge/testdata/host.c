// Drives the bridge the way a language binding does. Exits non-zero on failure.
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "libnodora.h"

enum { ADD, FAIL, ECHO, UNDEF, NULLPTR, MALFORMED, REENTER, WARN, HALT };

static int failed;
static long long engine, evaluator;

static char* reply(const char* json) {
	char* out = NodoraAlloc((long long)strlen(json) + 1);
	return strcpy(out, json);
}

static char* host(long long id, const char* args) {
	char buf[512];
	double a = 0, b = 0;
	switch (id) {
	case ADD:
		sscanf(args, "[%lf,%lf]", &a, &b);
		snprintf(buf, sizeof buf, "{\"data\":%.0f}", a + b);
		return reply(buf);
	case FAIL:
		return reply("{\"error\":\"boom\"}");
	case WARN:
		return reply("{\"error\":\"odd\",\"level\":\"warning\"}");
	case HALT:
		return reply("{\"halt\":\"stop\"}");
	case ECHO:
		snprintf(buf, sizeof buf, "{\"data\":%s}", args);
		return reply(buf);
	case UNDEF:
		return reply("{}");
	case MALFORMED:
		return reply("nope");
	case REENTER: {
		char* out = NodoraEvaluate(evaluator, "Add", "{\"x\":20,\"y\":22}");
		int ok = strstr(out, "\"r\":42") != NULL;
		NodoraFree(out);
		return reply(ok ? "{\"data\":\"reentered\"}" : "{\"error\":\"re-entry failed\"}");
	}
	default:
		return NULL;
	}
}

static void expect(const char* label, char* got, const char* want) {
	if (!strstr(got, want)) {
		fprintf(stderr, "%s: got %s, want %s\n", label, got, want);
		failed = 1;
	}
	NodoraFree(got);
}

static void reg(const char* name, const char* args, long long id) {
	char spec[512];
	snprintf(spec, sizeof spec,
		"{\"namespace\":\"host\",\"name\":\"%s\",\"args\":[%s],\"returnType\":\"any\"}", name, args);
	expect(name, NodoraEngineRegisterFunction(engine, spec, id, host), "{\"data\":true}");
}

static void eval(const char* rule, const char* input, const char* want) {
	expect(rule, NodoraEvaluate(evaluator, (char*)rule, (char*)input), want);
}

static void* worker(void* arg) {
	long n = (long)arg;
	char in[64], want[64];
	for (int i = 0; i < 2000; i++) {
		snprintf(in, sizeof in, "{\"x\":%ld,\"y\":%d}", n, i);
		snprintf(want, sizeof want, "\"r\":%ld}", n + i);
		eval("Add", in, want);
	}
	return NULL;
}

int main(int argc, char** argv) {
	const char* num2 = "{\"name\":\"a\",\"type\":\"number\"},{\"name\":\"b\",\"type\":\"number\"}";
	const char* opt = "{\"name\":\"a\",\"type\":\"any\",\"required\":false},"
					  "{\"name\":\"b\",\"type\":\"any\",\"required\":false}";
	engine = NodoraNewEngine();
	reg("add", num2, ADD);
	reg("fail", "", FAIL);
	reg("echo", opt, ECHO);
	reg("undef", "", UNDEF);
	reg("nullptr", "", NULLPTR);
	reg("malformed", "", MALFORMED);
	reg("reenter", "", REENTER);
	reg("warn", "", WARN);
	reg("halt", "", HALT);

	expect("duplicate", NodoraEngineRegisterFunction(engine, "{\"namespace\":\"host\",\"name\":\"add\",\"returnType\":\"any\"}", 0, host), "already registered");
	expect("bad spec", NodoraEngineRegisterFunction(engine, "nope", 0, host), "failed to parse function spec");
	expect("bad type", NodoraEngineRegisterFunction(engine, "{\"name\":\"f\",\"returnType\":\"x\"}", 0, host), "invalid returnType");
	expect("no callback", NodoraEngineRegisterFunction(engine, "{\"name\":\"f\",\"returnType\":\"any\"}", 0, NULL), "callback is required");

	expect("type check", NodoraEngineCompile(engine, "rule R { out r = host::add(\"x\", 1) }"), "\"error\"");

	char* compiled = NodoraEngineCompile(engine, 
		"rule Add { out r = host::add(input.x, input.y) }\n"
		"rule Const { out r = host::add(1, 2) }\n"
		"rule Fail { out r = host::fail() }\n"
		"rule Echo { out r = host::echo(input.x, input.y) }\n"
		"rule Undef { out r = is_defined(host::undef()) }\n"
		"rule NullPtr { out r = host::nullptr() }\n"
		"rule Malformed { out r = host::malformed() }\n"
		"rule Reenter { out r = host::reenter() }\n"
		"rule Warn { out r = host::warn() }\n"
		"rule Halt { out r = host::halt() }\n");
	const char* prefix = "{\"data\":";
	if (strncmp(compiled, prefix, strlen(prefix)) != 0) {
		fprintf(stderr, "compile: %s\n", compiled);
		return 1;
	}
	compiled[strlen(compiled) - 1] = '\0'; // unwrap the envelope
	char* created = NodoraEngineNewEvaluator(engine, compiled + strlen(prefix));
	if (sscanf(created, "{\"data\":%lld}", &evaluator) != 1) {
		fprintf(stderr, "new evaluator: %s\n", created);
		return 1;
	}
	NodoraFree(created);
	long long strictEvaluator;
	created = NodoraEngineNewEvaluatorWithOptions(engine, compiled + strlen(prefix), "{\"diagnostics\":{\"minLevel\":\"note\",\"failOn\":\"error\"}}");
	if (sscanf(created, "{\"data\":%lld}", &strictEvaluator) != 1) {
		fprintf(stderr, "new evaluator with options: %s\n", created);
		return 1;
	}
	NodoraFree(created);
	expect("bad options", NodoraEngineNewEvaluatorWithOptions(engine, compiled + strlen(prefix), "{\"diagnostics\":{\"minLevel\":\"loud\"}}"),
		"unknown diagnostic level");
	NodoraFree(compiled);

	eval("Add", "{\"x\":1,\"y\":2}", "\"r\":3}");
	eval("Add", "{\"x\":1}", "\"outputs\":{}"); // required argument is undefined
	eval("Const", "{}", "\"r\":3}");
	// a host error is a diagnostic, unless the evaluator aborts on errors
	eval("Fail", "{}", "\"message\":\"boom\",\"origin\":\"host::fail\"}");
	expect("strict Fail", NodoraEvaluate(strictEvaluator, "Fail", "{}"), "\"error\":\"execution error at op[0]: host::fail: boom\"");
	expect("strict Fail", NodoraEvaluate(strictEvaluator, "Fail", "{}"), "\"diagnostic\":{\"level\":\"error\",\"message\":\"boom\"");
	// a level below error is not recorded by default, and does not abort
	eval("Warn", "{}", "{\"data\":{\"outputs\":{},\"emitted_signals\":[]}}");
	expect("strict Warn", NodoraEvaluate(strictEvaluator, "Warn", "{}"), "\"level\":\"warning\",\"message\":\"odd\"");
	// a halt stops evaluation whatever the options
	eval("Halt", "{}", "{\"error\":\"execution error at op[0]: host::halt: stop\"}");
	NodoraDestroyEvaluator(strictEvaluator);
	eval("Echo", "{\"x\":{\"k\":[true,null,\"\\u017e\\u0000\"]},\"y\":1}", "\"r\":[{\"k\":[true,null,\"\xc5\xbe\\u0000\"]},1]");
	eval("Echo", "{\"x\":1}", "\"r\":[1]}");
	eval("Echo", "{\"y\":1}", "\"r\":[null,1]}");
	eval("Echo", "{}", "\"r\":[]}");
	eval("Undef", "{}", "\"r\":false}");
	eval("NullPtr", "{}", "returned a null response");
	eval("Malformed", "{}", "malformed host function response");
	eval("Reenter", "{}", "\"r\":\"reentered\"");

	// input schemas
	const char* schemas = "{\"app.schema\":\"Address { city: string }\\nApplicant { age: number, home: Address }\"}";
	const char* typed = "rule R for Applicant { out x = input.age }";
	expect("no schemas", NodoraEngineCompile(engine, typed), "no schema was provided");
	expect("null schemas", NodoraEngineCompileWithSchemas(engine, typed, NULL), "no schema was provided");
	expect("schema field", NodoraEngineCompileWithSchemas(engine, "rule R for Applicant { out x = input.home.cty }", schemas), "\"error\"");
	expect("bad schema", NodoraEngineCompileWithSchemas(engine, typed, "{\"bad.schema\":\"A {\\n  x string\\n}\"}"), "bad.schema:2:5: expected \\\":\\\"");
	expect("schema order", NodoraEngineCompileWithSchemas(engine, typed, "{\"b.schema\":\"B { y: Bar }\",\"a.schema\":\"A { x: Foo }\"}"),
		"b.schema:1:8: unknown type \\\"Bar\\\"\\na.schema");
	expect("schemas not an object", NodoraEngineCompileWithSchemas(engine, typed, "[]"), "schemas must be a JSON object");
	expect("schemas malformed", NodoraEngineCompileWithSchemas(engine, typed, "{\"a\":"), "schema \\\"a\\\" must be a string");
	expect("schema not a string", NodoraEngineCompileWithSchemas(engine, typed, "{\"a\":1}"), "schema \\\"a\\\" must be a string");
	expect("trailing data", NodoraEngineCompileWithSchemas(engine, typed, "{} {}"), "schemas must be a JSON object");
	expect("empty schemas", NodoraEngineCompileWithSchemas(engine, "rule R { out x = 1 }", "{}"), "{\"data\":");

	char* typedRuleset = NodoraEngineCompileWithSchemas(engine, typed, schemas);
	if (strncmp(typedRuleset, prefix, strlen(prefix)) != 0) {
		fprintf(stderr, "compile with schemas: %s\n", typedRuleset);
		return 1;
	}
	typedRuleset[strlen(typedRuleset) - 1] = '\0';
	created = NodoraEngineNewEvaluator(engine, typedRuleset + strlen(prefix));
	NodoraFree(typedRuleset);
	long long typedEvaluator;
	if (sscanf(created, "{\"data\":%lld}", &typedEvaluator) != 1) {
		fprintf(stderr, "new evaluator with schemas: %s\n", created);
		return 1;
	}
	NodoraFree(created);
	expect("valid input", NodoraEvaluate(typedEvaluator, "R", "{\"age\":30,\"home\":{\"city\":\"Paris\"}}"), "\"x\":30");
	expect("invalid input", NodoraEvaluate(typedEvaluator, "R", "{\"age\":\"30\"}"),
		"input does not match schema Applicant:\\n  input.age: expected number, got string\\n  input.home: missing required field");
	NodoraDestroyEvaluator(typedEvaluator);

	pthread_t threads[8];
	for (long i = 0; i < 8; i++) pthread_create(&threads[i], NULL, worker, (void*)i);
	for (int i = 0; i < 8; i++) pthread_join(threads[i], NULL);

	// functions of one engine are invisible to other engines
	char* call = "rule R { out r = host::fail() }";
	long long first = engine;
	engine = NodoraNewEngine();
	expect("other engine", NodoraEngineCompile(engine, call), "undefined function 'host::fail'");
	reg("fail", "", UNDEF);
	expect("other engine", NodoraEngineCompile(engine, call), "{\"data\":");
	expect("builtins", NodoraEngineCompile(engine, "rule R { out r = math::abs(input.x) }"), "{\"data\":");
	expect("builtin override", NodoraEngineRegisterFunction(engine, "{\"namespace\":\"math\",\"name\":\"abs\",\"returnType\":\"any\"}", 0, host), "already registered");
	NodoraDestroyEngine(engine);
	expect("destroyed compile", NodoraEngineCompile(engine, call), "engine not found");
	expect("destroyed evaluator", NodoraEngineNewEvaluator(engine, "{}"), "engine not found");
	expect("destroyed register", NodoraEngineRegisterFunction(engine, "{}", 0, host), "engine not found");

	// evaluators outlive their engine
	NodoraDestroyEngine(first);
	eval("Add", "{\"x\":1,\"y\":2}", "\"r\":3}");

	NodoraDestroyEvaluator(evaluator);
	return failed;
}
