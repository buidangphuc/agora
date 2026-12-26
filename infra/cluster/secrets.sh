K=(kubectl --context kind-marketplace)
MINIO_KEYS="MINIO_KMS_SECRET_KEY MINIO_ROOT_PASSWORD MINIO_ROOT_USER"

kms_key() {
  printf 'agora:%s' "$(openssl rand -base64 32)"
}

secret_data() {
  "${K[@]}" -n "$1" get secret "$2" --ignore-not-found \
    -o go-template='{{range $key, $value := .data}}{{$key}} {{$value}}{{"\n"}}{{end}}'
}

missing_keys() {
  local held key
  held="$(secret_data "$1" "$2" | cut -d' ' -f1)" || return 1
  shift 2
  for key in "$@"; do
    grep -qx -- "${key}" <<<"${held}" || echo "${key}"
  done
}

add_to_secret() {
  local found
  if [ -z "$3" ]; then
    echo "secret $2 exists"
    return
  fi
  found="$("${K[@]}" -n "$1" get secret "$2" --ignore-not-found -o name)" || return 1
  if [ -n "${found}" ]; then
    printf 'data:\n%s' "$3" | "${K[@]}" -n "$1" patch secret "$2" --type merge --patch-file /dev/stdin
  else
    printf 'apiVersion: v1\nkind: Secret\nmetadata:\n  name: %s\ndata:\n%s' "$2" "$3" | "${K[@]}" -n "$1" create -f -
  fi
}
