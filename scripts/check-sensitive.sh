#!/usr/bin/env bash
set -euo pipefail

repo_root="$(git rev-parse --show-toplevel)"
cd "$repo_root"

if [[ "${1:-}" != "" && "${1:-}" != "--staged" ]]; then
  echo "用法: $0 [--staged]" >&2
  exit 2
fi

if git diff --cached --quiet; then
  echo "敏感数据检查：没有待提交的变更。"
  exit 0
fi

failed=0
warned=0

scan() {
  local label="$1"
  local pattern="$2"
  local severity="$3"
  local hits

  hits="$(
    git grep --cached -n -I -P -e "$pattern" -- . \
      ':(exclude)scripts/check-sensitive.sh' 2>/dev/null || true
  )"
  if [[ -z "$hits" ]]; then
    return
  fi

  echo
  if [[ "$severity" == "hard" ]]; then
    echo "❌ $label"
    failed=1
  else
    echo "⚠️  $label"
    warned=1
  fi
  printf '%s\n' "$hits" | cut -d: -f1-2 | sed 's/^/   - /'
}

check_paths() {
  local file
  while IFS= read -r file; do
    [[ -z "$file" ]] && continue
    case "$file" in
      .env.example)
        continue
        ;;
      .env|.env.*|*.db|*.sqlite|*.sqlite3|*.dump|*.sql.gz|*.bak|*.har|*.pem|*.key|*.p12|*.pfx|*.crt|*.log|secrets/*|certs/*|import/*)
        echo "❌ 禁止提交敏感文件：$file"
        failed=1
        ;;
    esac
  done < <(git diff --cached --name-only --diff-filter=ACMR)
}

check_images() {
  local file
  while IFS= read -r file; do
    [[ -z "$file" ]] && continue
    case "$file" in
      *.png|*.PNG|*.jpg|*.JPG|*.jpeg|*.JPEG|*.webp|*.WEBP|*.gif|*.GIF|*.bmp|*.BMP)
        echo "⚠️  图片文件需人工确认不含真实车辆、地址、VIN、坐标或日志：$file"
        warned=1
        ;;
    esac
  done < <(git diff --cached --name-only --diff-filter=ACMR)
}

check_paths
check_images

scan "私钥文件内容" '-----BEGIN ([A-Z0-9 ]+ )?PRIVATE KEY-----' hard
scan "Google API Key" 'AIza[0-9A-Za-z_-]{35}' hard
scan "OpenAI 或通用 API Key" '(sk|rk)-[A-Za-z0-9_-]{20,}' hard
scan "GitHub Token" '(gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})' hard
scan "Slack Token" 'xox[baprs]-[A-Za-z0-9-]{10,}' hard
scan "AWS Access Key" 'AKIA[0-9A-Z]{16}' hard
scan "JWT" 'eyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}' hard
scan "含凭据的数据库连接串" '(postgres|postgresql|mysql|mariadb|redis|mongodb)://[^[:space:]/]+:[^[:space:]@]+@' hard
scan "疑似敏感变量赋值" '(^|[^A-Za-z0-9])(PASSWORD|PASSWD|PASS|SECRET|TOKEN|API_KEY|PRIVATE_KEY|ENCRYPTION_KEY)[[:space:]]*=[[:space:]]*(?!(process\.env|import\.meta\.env|\$\{|<|your|example|changeme|xxx|replace|placeholder))[A-Za-z0-9_./+=-]{10,}' hard

scan "疑似 VIN" '(^|[^A-Za-z0-9])[A-HJ-NPR-Z0-9]{17}([^A-Za-z0-9]|$)' warn
scan "疑似经纬度" '(?!0{1,3}\.0{4,}[[:space:]]*,[[:space:]]*0{1,3}\.0{4,})-?[0-9]{1,3}\.[0-9]{4,}[[:space:]]*,[[:space:]]*-?[0-9]{1,3}\.[0-9]{4,}' warn
scan "疑似邮箱" '[A-Za-z0-9._%+-]+@(?!(example\.(com|org)|test\.invalid))[A-Za-z0-9.-]+\.[A-Za-z]{2,}' warn
scan "疑似手机号" '(^|[^0-9])1[3-9][0-9]{9}([^0-9]|$)' warn
scan "疑似中文详细地址" '(省|市)[^，。；、]{0,24}(区|县)[^，。；、]{0,24}(街道|路|镇|村)' warn

if (( failed )); then
  echo
  echo "敏感数据检查未通过：请移除或替换上述内容后再提交。" >&2
  exit 1
fi

if (( warned )); then
  echo
  echo "敏感数据检查通过，但存在需要人工确认的警告。" >&2
  exit 0
fi

echo
echo "敏感数据检查通过。"
