#!/usr/bin/env bash
# API smoke test: healthz → config → ingest → pending → confirm → next → result → report
set -euo pipefail

BASE="${AIJIANLI_BASE_URL:-http://127.0.0.1:8787}"
PLATFORM_ID="smoke-$(date +%s)"

fail() {
	echo "FAIL: $*" >&2
	exit 1
}

json_field() {
	local json="$1" field="$2"
	python3 -c "import json,sys; d=json.load(sys.stdin); v=d.get('$field'); print('' if v is None else v)" <<<"$json"
}

echo "==> GET /healthz"
body="$(curl -sf "$BASE/healthz")" || fail "healthz unreachable (is server running on $BASE?)"
[[ "$body" == "ok" ]] || fail "healthz body=$body"
echo "ok"

echo "==> PUT /api/config"
config='{
  "cities": ["北京"],
  "keywords": ["Go"],
  "salary_min": 20,
  "salary_max": 40,
  "min_score": 70,
  "daily_collect_max": 50,
  "daily_apply_max": 20,
  "interval_min_sec": 8,
  "interval_max_sec": 25,
  "greeting_template": "您好，我对贵司岗位很感兴趣",
  "dedup_days": 14,
  "exclude_keywords": [],
  "exclude_companies": []
}'
curl -sf -X PUT "$BASE/api/config" \
	-H 'Content-Type: application/json' \
	-d "$config" >/dev/null || fail "PUT config"
echo "config saved"

echo "==> POST /api/jobs/ingest"
job=$(cat <<EOF
{
  "platform_id": "$PLATFORM_ID",
  "title": "Go 开发工程师",
  "company": "烟雾测试科技",
  "city": "北京",
  "salary_min": 25,
  "salary_max": 35,
  "salary_text": "25-35K",
  "jd": "负责 Go 后端服务开发与 Kafka 消息队列维护",
  "url": "https://www.zhipin.com/job/$PLATFORM_ID"
}
EOF
)
ingest="$(curl -sf -X POST "$BASE/api/jobs/ingest" \
	-H 'Content-Type: application/json' \
	-d "$job")" || fail "ingest"
match_id="$(json_field "$ingest" id)"
status="$(json_field "$ingest" status)"
score="$(json_field "$ingest" score)"
[[ -n "$match_id" && "$match_id" != "0" ]] || fail "ingest missing id: $ingest"
[[ "$status" == "pending_confirm" ]] || fail "ingest status=$status want pending_confirm"
[[ "$score" == "80" ]] || fail "ingest score=$score want 80 (set AIJIANLI_LLM_FAKE=1?)"
echo "ingested match_id=$match_id score=$score"

echo "==> GET /api/matches?status=pending_confirm"
pending="$(curl -sf "$BASE/api/matches?status=pending_confirm")" || fail "list pending"
python3 -c "
import json, sys
items = json.load(sys.stdin)
ids = [m['id'] for m in items]
mid = int('$match_id')
if mid not in ids:
    sys.exit(f'match {mid} not in pending list: {ids}')
print(f'pending count={len(items)}')
" <<<"$pending"

echo "==> POST /api/matches/confirm"
confirm="$(curl -sf -X POST "$BASE/api/matches/confirm" \
	-H 'Content-Type: application/json' \
	-d "{\"ids\": [$match_id]}")" || fail "confirm"
updated="$(json_field "$confirm" updated)"
[[ "$updated" == "1" ]] || fail "confirm updated=$updated"
echo "confirmed"

echo "==> GET /api/queue/next"
next="$(curl -sf "$BASE/api/queue/next")" || fail "queue next"
next_id="$(json_field "$next" id)"
[[ "$next_id" == "$match_id" ]] || fail "next id=$next_id want $match_id"
template="$(json_field "$next" greeting_template)"
[[ -n "$template" ]] || fail "missing greeting_template"
echo "next match_id=$next_id"

echo "==> POST /api/queue/result"
result="$(curl -sf -X POST "$BASE/api/queue/result" \
	-H 'Content-Type: application/json' \
	-d "{\"match_id\": $match_id, \"ok\": true, \"error_code\": \"\", \"message\": \"smoke\"}")" || fail "queue result"
result_status="$(json_field "$result" status)"
[[ "$result_status" == "greeted" ]] || fail "result status=$result_status want greeted"
echo "greeted"

echo "==> GET /api/report/today"
report="$(curl -sf "$BASE/api/report/today")" || fail "report"
greeted="$(json_field "$report" greeted)"
collected="$(json_field "$report" collected)"
echo "report collected=$collected greeted=$greeted"

echo "SMOKE OK"
