{{- range $store := .Values.stores }}
{{- $text := $.Files.Get $store | required (printf "no manifest for the store %s" $store) }}
{{- range $doc := regexSplit "(?m)^---[ \t]*$" $text -1 }}
{{- with $object := fromYaml $doc }}
{{- if $.Values.running }}
---
{{ $doc }}
{{- else if not (has $object.kind (list "Job" "CronJob")) }}
---
{{- if has $object.kind (list "Deployment" "StatefulSet") }}
{{- $_ := set $object.spec "replicas" 0 }}
{{ toYaml $object }}
{{- else }}
{{ $doc }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}
