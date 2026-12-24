{{/*
Shared pod/container spec so the Deployment (default) and the canary Rollout
(rollout.enabled) render from ONE source and cannot drift (add-canary-deploys D2).

- "service.container" renders the single container list item (image, ports,
  resources, envFrom/env, and the gRPC/HTTP probe blocks) at base indent 0.
- "service.podSpec" renders the pod `spec` body (serviceAccountName + containers)
  at base indent 0; callers `include` it with `nindent 6` under `template.spec:`.

The output is byte-identical to the pre-canary inline Deployment pod spec.
*/}}
{{- define "service.image" -}}
{{- $image := printf "agora-%s" .Values.name -}}
{{ .Values.image.repo | default (printf "%s/%s" .Values.global.registry $image) }}:{{ index .Values.images $image | default .Values.defaultTag }}
{{- end -}}

{{- define "service.migrateImage" -}}
{{- $image := include "service.image" . -}}
{{- if .Values.migrate.tag -}}
{{ regexReplaceAll ":[^:/]*$" $image "" }}:{{ .Values.migrate.tag }}
{{- else -}}
{{ $image }}
{{- end -}}
{{- end -}}

{{- define "service.pullPolicy" -}}
{{ .Values.image.pullPolicy | default .Values.global.imagePullPolicy | default "IfNotPresent" }}
{{- end -}}

{{- define "service.env" -}}
{{- $env := deepCopy (.Values.global.env | default dict) -}}
{{- range $k, $v := .Values.env }}{{- $_ := set $env $k $v }}{{- end -}}
{{- toYaml $env -}}
{{- end -}}

{{- define "service.container" -}}
- name: {{ .Values.name }}
  image: "{{ include "service.image" . }}"
  imagePullPolicy: {{ include "service.pullPolicy" . }}
  ports:
    - containerPort: {{ .Values.containerPort }}
    {{- if .Values.jwksPort }}
    - name: jwks
      containerPort: {{ .Values.jwksPort }}
    {{- end }}
  {{- with .Values.resources }}
  resources:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- if or .Values.secrets.enabled .Values.secrets.existingSecret }}
  envFrom:
    - secretRef:
        name: {{ ternary (printf "%s-env" .Values.name) .Values.secrets.existingSecret .Values.secrets.enabled }}
  {{- end }}
  {{- with include "service.env" . | fromYaml }}
  env:
    {{- range $k, $v := . }}
    - name: {{ $k }}
      value: {{ $v | quote }}
    {{- end }}
  {{- end }}
  {{- if gt (int .Values.grpcPort) 0 }}
  {{- /* gRPC service: native K8s gRPC probes (readiness + liveness + startup) */}}
  readinessProbe:
    grpc:
      port: {{ .Values.grpcPort }}
    initialDelaySeconds: {{ .Values.probes.initialDelaySeconds }}
    periodSeconds: {{ .Values.probes.periodSeconds }}
    failureThreshold: {{ .Values.probes.failureThreshold }}
  livenessProbe:
    grpc:
      port: {{ .Values.grpcPort }}
      {{- with .Values.probes.livenessService }}
      service: {{ . | quote }}
      {{- end }}
    initialDelaySeconds: {{ .Values.probes.initialDelaySeconds }}
    periodSeconds: {{ .Values.probes.periodSeconds }}
    failureThreshold: {{ .Values.probes.failureThreshold }}
  startupProbe:
    grpc:
      port: {{ .Values.grpcPort }}
    initialDelaySeconds: {{ .Values.probes.initialDelaySeconds }}
    periodSeconds: {{ .Values.probes.periodSeconds }}
    failureThreshold: {{ .Values.probes.startup.failureThreshold }}
  {{- else if .Values.healthPath }}
  {{- /* HTTP service: readiness (as before) + liveness + startup */}}
  readinessProbe:
    httpGet:
      path: {{ .Values.healthPath }}
      port: {{ .Values.containerPort }}
    initialDelaySeconds: {{ .Values.probes.initialDelaySeconds }}
    periodSeconds: {{ .Values.probes.periodSeconds }}
    failureThreshold: {{ .Values.probes.failureThreshold }}
  livenessProbe:
    httpGet:
      path: {{ .Values.healthPath }}
      port: {{ .Values.containerPort }}
    initialDelaySeconds: {{ .Values.probes.initialDelaySeconds }}
    periodSeconds: {{ .Values.probes.periodSeconds }}
    failureThreshold: {{ .Values.probes.failureThreshold }}
  startupProbe:
    httpGet:
      path: {{ .Values.healthPath }}
      port: {{ .Values.containerPort }}
    initialDelaySeconds: {{ .Values.probes.initialDelaySeconds }}
    periodSeconds: {{ .Values.probes.periodSeconds }}
    failureThreshold: {{ .Values.probes.startup.failureThreshold }}
  {{- end }}
{{- end -}}

{{- define "service.presyncAnnotations" -}}
{{- if .Values.migrate.enabled -}}
annotations:
  argocd.argoproj.io/hook: PreSync
  argocd.argoproj.io/sync-wave: "-1"
{{- end -}}
{{- end -}}

{{- define "service.podSpec" -}}
{{- if .Values.secrets.enabled -}}
serviceAccountName: {{ .Values.name }}
{{ end -}}
containers:
  {{- include "service.container" . | nindent 2 }}
{{- end -}}
