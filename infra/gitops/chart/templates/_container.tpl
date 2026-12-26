{{/*
Shared parts of the Deployment and the migrate Job.

- "service.container" renders the single container list item (image, ports,
  resources, envFrom/env, and the gRPC/HTTP probe blocks) at base indent 0.
- "service.podSpec" renders the pod `spec` body (containers)
  at base indent 0; callers `include` it with `nindent 6` under `template.spec:`.
*/}}
{{- define "service.image" -}}
{{- $image := printf "agora-%s" .Values.name -}}
{{ .Values.image.repo | default (printf "%s/%s" .Values.global.registry $image) }}:{{ index .Values.images $image | default .Values.defaultTag }}
{{- end -}}

{{- define "service.migrateImage" -}}
{{- $image := required "migrate.enabled needs migrate.image, the migration image of the context" .Values.migrate.image -}}
{{ .Values.global.registry }}/{{ $image }}:{{ include "service.migrateTag" . }}
{{- end -}}

{{- define "service.migrateTag" -}}
{{ .Values.migrate.tag | default (index .Values.images .Values.migrate.image) | default .Values.defaultTag }}
{{- end -}}

{{- define "service.pullPolicy" -}}
{{ .Values.image.pullPolicy | default .Values.global.imagePullPolicy | default "IfNotPresent" }}
{{- end -}}

{{- define "service.env" -}}
{{- $env := deepCopy (.Values.global.env | default dict) -}}
{{- range $k, $v := .Values.env }}{{- $_ := set $env $k $v }}{{- end -}}
{{- range $k, $v := (.worker | default dict).env }}{{- $_ := set $env $k $v }}{{- end -}}
{{- toYaml $env -}}
{{- end -}}

{{- define "service.container" -}}
{{- $worker := .worker | default dict -}}
- name: {{ $worker.name | default .Values.name }}
  image: "{{ include "service.image" . }}"
  imagePullPolicy: {{ include "service.pullPolicy" . }}
  {{- with $worker.command }}
  command:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- if and .Values.volume (not .worker) }}
  volumeMounts:
    - name: data
      mountPath: {{ .Values.volume.path }}
  {{- end }}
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
  {{- if .Values.secrets.enabled }}
  envFrom:
    - secretRef:
        name: {{ .Values.name }}-env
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

{{- define "service.podSpec" -}}
automountServiceAccountToken: false
containers:
  {{- include "service.container" . | nindent 2 }}
{{- if and .Values.volume (not .worker) }}
volumes:
  - name: data
    persistentVolumeClaim:
      claimName: {{ .Values.name }}-data
{{- end }}
{{- end -}}
