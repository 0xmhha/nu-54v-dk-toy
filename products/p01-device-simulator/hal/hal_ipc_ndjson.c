/* Line-delimited JSON-RPC (NDJSON) IPC & strict Hex / JSON field helpers. */
#include "hal_sim.h"

#include <ctype.h>
#include <stdlib.h>
#include <string.h>

void hal_hex_encode(const uint8_t *in, size_t len, char *out)
{
	static const char hex[] = "0123456789abcdef";
	for (size_t i = 0; i < len; ++i) {
		out[2u * i] = hex[in[i] >> 4];
		out[2u * i + 1u] = hex[in[i] & 0x0fu];
	}
	out[2u * len] = '\0';
}

static int hex_nibble(char c)
{
	if (c >= '0' && c <= '9') return c - '0';
	if (c >= 'a' && c <= 'f') return c - 'a' + 10;
	if (c >= 'A' && c <= 'F') return c - 'A' + 10;
	return -1;
}

int hal_hex_decode(const char *hex, uint8_t *out, size_t max_len, size_t *out_len)
{
	if (!hex || !out || !out_len) return -1;
	while (*hex == ' ' || *hex == '\t' || *hex == '\r' || *hex == '\n') ++hex;
	if (hex[0] == '0' && (hex[1] == 'x' || hex[1] == 'X')) hex += 2;
	size_t n = strlen(hex);
	while (n > 0 && (hex[n - 1] == ' ' || hex[n - 1] == '\t' || hex[n - 1] == '\r' || hex[n - 1] == '\n')) --n;
	if ((n & 1u) != 0) return -1;
	size_t bytes = n / 2u;
	if (bytes > max_len) return -1;
	for (size_t i = 0; i < bytes; ++i) {
		int hi = hex_nibble(hex[2u * i]);
		int lo = hex_nibble(hex[2u * i + 1u]);
		if (hi < 0 || lo < 0) return -1;
		out[i] = (uint8_t)((hi << 4) | lo);
	}
	*out_len = bytes;
	return 0;
}

/* Locate `"key" : <value>` at top-level or nested JSON object (skipping quoted strings properly). */
static const char *find_json_value(const char *json, const char *key)
{
	if (!json || !key) return NULL;
	size_t klen = strlen(key);
	const char *p = json;
	int depth = 0;

	while (*p) {
		if (*p == '{' || *p == '[') {
			++depth;
			++p;
			continue;
		}
		if (*p == '}' || *p == ']') {
			if (depth > 0) --depth;
			++p;
			continue;
		}
		if (*p == '"') {
			const char *start = ++p;
			while (*p && *p != '"') {
				if (*p == '\\' && p[1]) p += 2;
				else ++p;
			}
			size_t slen = (size_t)(p - start);
			if (*p == '"') ++p;
			const char *q = p;
			while (*q == ' ' || *q == '\t' || *q == '\r' || *q == '\n') ++q;
			if (*q == ':' && depth == 1 && slen == klen && memcmp(start, key, klen) == 0) {
				++q;
				while (*q == ' ' || *q == '\t' || *q == '\r' || *q == '\n') ++q;
				return q;
			}
			continue;
		}
		++p;
	}
	return NULL;
}

bool hal_json_get_string(const char *json, const char *key, char *out, size_t out_cap)
{
	if (!out || out_cap == 0) return false;
	const char *v = find_json_value(json, key);
	if (!v || *v != '"') return false;
	++v;
	size_t w = 0;
	while (*v && *v != '"') {
		char ch = *v++;
		if (ch == '\\') {
			if (!*v) return false;
			char esc = *v++;
			switch (esc) {
			case '"': ch = '"'; break;
			case '\\': ch = '\\'; break;
			case '/': ch = '/'; break;
			case 'n': ch = '\n'; break;
			case 'r': ch = '\r'; break;
			case 't': ch = '\t'; break;
			default: ch = esc; break;
			}
		}
		if (w + 1u >= out_cap) return false;
		out[w++] = ch;
	}
	if (*v != '"') return false;
	out[w] = '\0';
	return true;
}

bool hal_json_get_int64(const char *json, const char *key, int64_t *out)
{
	if (!out) return false;
	const char *v = find_json_value(json, key);
	if (!v) return false;
	if (*v != '-' && !isdigit((unsigned char)*v)) return false;
	char *end = NULL;
	long long parsed = strtoll(v, &end, 10);
	if (!end || end == v) return false;
	*out = (int64_t)parsed;
	return true;
}

bool hal_json_get_bool(const char *json, const char *key, bool *out)
{
	if (!out) return false;
	const char *v = find_json_value(json, key);
	if (!v) return false;
	if (strncmp(v, "true", 4) == 0) {
		*out = true;
		return true;
	}
	if (strncmp(v, "false", 5) == 0) {
		*out = false;
		return true;
	}
	return false;
}

bool hal_json_get_int_pair(const char *json, const char *key, int *a, int *b)
{
	if (!a || !b) return false;
	const char *v = find_json_value(json, key);
	if (!v || *v != '[') return false;
	++v;
	while (*v == ' ' || *v == '\t') ++v;
	char *e1 = NULL;
	long v1 = strtol(v, &e1, 10);
	if (!e1 || e1 == v) return false;
	v = e1;
	while (*v == ' ' || *v == '\t') ++v;
	if (*v != ',') return false;
	++v;
	while (*v == ' ' || *v == '\t') ++v;
	char *e2 = NULL;
	long v2 = strtol(v, &e2, 10);
	if (!e2 || e2 == v) return false;
	*a = (int)v1;
	*b = (int)v2;
	return true;
}

void hal_json_escape_write(FILE *fp, const char *s)
{
	fputc('"', fp);
	if (s) {
		for (; *s; ++s) {
			unsigned char c = (unsigned char)*s;
			switch (c) {
			case '"': fputs("\\\"", fp); break;
			case '\\': fputs("\\\\", fp); break;
			case '\n': fputs("\\n", fp); break;
			case '\r': fputs("\\r", fp); break;
			case '\t': fputs("\\t", fp); break;
			default:
				if (c < 0x20u) fprintf(fp, "\\u%04x", c);
				else fputc(c, fp);
				break;
			}
		}
	}
	fputc('"', fp);
}

void hal_ipc_write_line(const char *line)
{
	if (!line) return;
	fputs(line, stdout);
	fputc('\n', stdout);
	fflush(stdout);
}

int hal_ipc_read_line(FILE *fp, char *buf, size_t cap)
{
	if (!fp || !buf || cap < 2u) return -1;
	if (!fgets(buf, (int)cap, fp)) return 0; /* EOF */
	size_t n = strlen(buf);
	/* If line exceeded buffer, drain until newline and report error. */
	if (n == cap - 1u && buf[n - 1u] != '\n') {
		int ch;
		while ((ch = fgetc(fp)) != EOF && ch != '\n') { /* drain */ }
		return -2;
	}
	while (n > 0 && (buf[n - 1u] == '\n' || buf[n - 1u] == '\r')) buf[--n] = '\0';
	return 1;
}
