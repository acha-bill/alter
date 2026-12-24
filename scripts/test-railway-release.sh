#!/usr/bin/env bash
# Run the release script against local fixtures, without credentials or a network.
set -euo pipefail
cd "$(dirname "$0")/.."

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
sha=$(git rev-parse HEAD)
mkdir "$tmp/bin"
# Keep the real Railway CLI and HTTP clients out of the test environment.
for tool in bash sh git jq cat dirname; do
  ln -s "$(type -P "$tool")" "$tmp/bin/$tool"
done

cat >"$tmp/bin/railway" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
fail() {
  echo "$*" >>"$FIXTURE/error"
  exit 2
}
[[ ${RAILWAY_TOKEN:-} == offline-test-only ]] || fail "missing project token"
command=$1
shift
case "$command" in
  up) context=${1#./}; shift ;;
  deployment) [[ $1 == list ]] || fail "unexpected deployment command"; shift ;;
  *) fail "unexpected Railway command" ;;
esac

service= project= environment= message= limit= root= detach= json=
while (($#)); do
  case "$1" in
    --service) service=$2; shift ;;
    --project) project=$2; shift ;;
    --environment) environment=$2; shift ;;
    --message) message=$2; shift ;;
    --limit) limit=$2; shift ;;
    --path-as-root) root=yes ;;
    --detach) detach=yes ;;
    --json) json=yes ;;
    *) fail "unexpected CLI flag" ;;
  esac
  shift
done
[[ -n $project && -n $environment && -n $json ]] || fail "missing target or JSON flag"
case "$service" in
  api) expected=apps/api; n=1 ;;
  worker) expected=apps/api; n=2 ;;
  web) expected=apps/web; n=3 ;;
  gateway) expected=infra/gateway; n=4 ;;
  admin-api) expected=apps/api; n=5 ;;
  admin) expected=apps/admin; n=6 ;;
  *) fail "unexpected service" ;;
esac
id="11111111-1111-4111-8111-11111111111$n"
if [[ $command == up ]]; then
  [[ ${context%/} == "$expected" && -n $root && -n $detach && $message == *"$GITHUB_SHA"* ]] || fail "wrong build context or upload flags for $service"
  echo "up $service" >>"$FIXTURE/events"
  if [[ $SCENARIO == missing && $service == api ]]; then
    echo '{"logsUrl":"https://example.invalid/only"}'
  else
    printf '{"deploymentId":"%s"}\n' "$id"
  fi
  exit 0
fi
[[ $limit == 100 ]] || fail "missing deployment history limit"
attempt=1
file=$FIXTURE/$service
if [[ -f $file ]]; then attempt=$(( $(cat "$file") + 1 )); fi
echo "$attempt" >"$file"
status=SUCCESS
case "$SCENARIO:$service:$attempt" in
  retry:api:1) exit 1 ;;
  retry:api:2) echo '{broken'; exit 0 ;;
  timeout:api:*) echo '[{"id":"old","status":"SUCCESS"}]'; exit 0 ;;
  failed:worker:1|success:api:1) status=BUILDING ;;
  failed:worker:*) status=FAILED ;;
esac
if [[ $status == SUCCESS ]]; then echo "ready $service" >>"$FIXTURE/events"; fi
# Never accept the first result just because it succeeded.
printf '[{"id":"old","status":"SUCCESS"},{"id":"%s","status":"%s"}]\n' "$id" "$status"
MOCK

cat >"$tmp/bin/curl" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
[[ -z ${RAILWAY_TOKEN:-} ]] || { echo "Railway token reached curl" >>"$FIXTURE/error"; exit 2; }
url= output= write=
while (($#)); do
  case "$1" in
    https://*) url=$1 ;;
    -o|--output) output=$2; shift ;;
    -w|--write-out) write=$2; shift ;;
  esac
  shift
done
code=200
case "$url" in
  https://admin.sayhiforme.com/admin-api/session)
    body=''; code='302 https://sayhiforme.cloudflareaccess.com/cdn-cgi/access/login'
    if [[ $SCENARIO == exposed ]]; then code='200 '; fi ;;
  https://sayhiforme.com/healthz) body=ok ;;
  https://sayhiforme.com/v1/config) body='{"env":"production","test_members":false}' ;;
  https://sayhiforme.com/v1/me) body='{}'; code=401 ;;
  *) echo "unexpected smoke URL" >>"$FIXTURE/error"; exit 2 ;;
esac
path=${url#https://sayhiforme.com}
case "$SCENARIO:$path" in
  health:/healthz) body=unhealthy ;;
  staging:/v1/config) body='{"env":"staging","test_members":false}' ;;
  config:/v1/config) body='{"env":"production","test_members":true}' ;;
  auth:/v1/me) code=200 ;;
esac
echo "$path" >>"$FIXTURE/smoke"
if [[ -n $output ]]; then printf '%s' "$body" >"$output"; else printf '%s' "$body"; fi
if [[ -n $write ]]; then printf '%s' "$code"; fi
# An interrupted request can have produced apparently valid output first.
if [[ $SCENARIO == interrupted && $path == /healthz ]]; then exit 18; fi
MOCK
printf '#!/bin/sh\nexit 0\n' >"$tmp/bin/sleep"
chmod +x "$tmp/bin/"{railway,curl,sleep}

run_case() {
  local scenario=$1 result=$2 expected=$3 smoke=${4:-} dir="$tmp/$1" actual=success commit=$sha
  if [[ $scenario == wrong-sha ]]; then commit=0000000000000000000000000000000000000000; fi
  mkdir "$dir"
  : >"$dir/events"
  : >"$dir/smoke"
  env -i PATH="$tmp/bin" HOME="$tmp" GITHUB_SHA="$commit" GITHUB_STEP_SUMMARY="$dir/summary" \
    RAILWAY_TOKEN=offline-test-only FIXTURE="$dir" SCENARIO="$scenario" \
    bash scripts/deploy-railway.sh >"$dir/log" 2>&1 || actual=failure
  if [[ -f $dir/error || $result != "$actual" ||
        $(tr '\n' ' ' <"$dir/events") != "${expected:+$expected }" ||
        $(tr '\n' ' ' <"$dir/smoke") != "${smoke:+$smoke }" ]]; then
    echo "FAIL $scenario ($actual)" >&2
    cat "$dir/events" "$dir/smoke" "$dir/log" >&2
    if [[ -f $dir/error ]]; then cat "$dir/error" >&2; fi
    exit 1
  fi
  if [[ $scenario == wrong-sha ]]; then
    grep -q 'Wrong release checkout' "$dir/log" || { echo "FAIL wrong SHA accepted" >&2; exit 1; }
  fi
  if [[ $scenario == timeout ]]; then
    [[ $(cat "$dir/api") == 90 ]] && grep -q 'did not become healthy in time' "$dir/log" ||
      { echo "FAIL missing deployment ID was not retried to the timeout" >&2; exit 1; }
  fi
  echo "ok  $scenario"
}

all='up api ready api up worker ready worker up web ready web up gateway ready gateway up admin-api ready admin-api up admin ready admin'
checks='/healthz /v1/config /v1/me https://admin.sayhiforme.com/admin-api/session'
run_case success success "$all" "$checks"
run_case retry success "$all" "$checks"
run_case wrong-sha failure ''
run_case failed failure 'up api ready api up worker'
run_case missing failure 'up api'
run_case timeout failure 'up api'
run_case health failure "$all" '/healthz'
run_case interrupted failure "$all" '/healthz'
run_case staging failure "$all" '/healthz /v1/config'
run_case config failure "$all" '/healthz /v1/config'
run_case auth failure "$all" '/healthz /v1/config /v1/me'
run_case exposed failure "$all" "$checks"
