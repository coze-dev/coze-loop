#!/usr/bin/env bash
# Verify every image pinned in release/deployment/docker-compose/.env is
# still resolvable from its registry. See coze-dev/coze-loop#729 / #730.
set -u
ENV_FILE="${1:-release/deployment/docker-compose/.env}"
command -v docker >/dev/null 2>&1 || { echo "docker is required" >&2; exit 2; }
[ -f "$ENV_FILE" ] || { echo "env file not found: $ENV_FILE" >&2; exit 2; }

# Collect *_IMAGE_REGISTRY / *_IMAGE_REPOSITORY / *_IMAGE_NAME / *_IMAGE_TAG
# groups without sourcing the file.
declare -A registry repository name tag
while IFS='=' read -r key value; do
  case "$key" in
    *_IMAGE_REGISTRY)   registry["${key%_IMAGE_REGISTRY}"]="$value" ;;
    *_IMAGE_REPOSITORY) repository["${key%_IMAGE_REPOSITORY}"]="$value" ;;
    *_IMAGE_NAME)       name["${key%_IMAGE_NAME}"]="$value" ;;
    *_IMAGE_TAG)        tag["${key%_IMAGE_TAG}"]="$value" ;;
  esac
done < <(grep -E '^[A-Z_]+_IMAGE_(REGISTRY|REPOSITORY|NAME|TAG)=' "$ENV_FILE")

failures=0
for group in "${!tag[@]}"; do
  ref="${registry[$group]:-docker.io}/${repository[$group]}/${name[$group]}:${tag[$group]}"
  # Locally built images (see #729) are not expected on any registry.
  if [ "${repository[$group]}/${name[$group]}" = "cozedev/coze-loop-minio" ]; then
    printf '%-8s %-12s %s (locally built, skipped)\n' "SKIP" "$group" "$ref"
    continue
  fi
  if docker manifest inspect "$ref" >/dev/null 2>&1; then
    printf '%-8s %-12s %s\n' "OK" "$group" "$ref"
  else
    # Retry once: transient network errors must not fail the check.
    sleep 5
    if docker manifest inspect "$ref" >/dev/null 2>&1; then
      printf '%-8s %-12s %s\n' "OK" "$group" "$ref"
    else
      printf '%-8s %-12s %s\n' "FAIL" "$group" "$ref"
      failures=$((failures + 1))
    fi
  fi
done

if [ "$failures" -gt 0 ]; then
  echo "$failures image reference(s) are NOT resolvable."
  exit 1
fi
echo "All pinned images are resolvable."
exit 0
