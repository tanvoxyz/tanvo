{{/* The chart's name. */}}
{{- define "tanvo-cloud.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/* The release's resource name prefix. */}}
{{- define "tanvo-cloud.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else if contains (include "tanvo-cloud.name" .) .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name (include "tanvo-cloud.name" .) | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}

{{/* The labels of every resource. */}}
{{- define "tanvo-cloud.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" }}
app.kubernetes.io/name: {{ include "tanvo-cloud.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- with .Values.router.region }}
tanvo.xyz/region: {{ . | quote }}
{{- end }}
{{- end }}

{{/* The selector labels of a component; call with (dict "root" $ "component" "router"). */}}
{{- define "tanvo-cloud.selectorLabels" -}}
app.kubernetes.io/name: {{ include "tanvo-cloud.name" .root }}
app.kubernetes.io/instance: {{ .root.Release.Name }}
app.kubernetes.io/component: {{ .component }}
{{- end }}

{{/* The image. */}}
{{- define "tanvo-cloud.image" -}}
{{ .Values.image.repository }}:{{ .Values.image.tag | default .Chart.AppVersion }}
{{- end }}

{{/* The Secret of the secret variables. */}}
{{- define "tanvo-cloud.secretName" -}}
{{- default (include "tanvo-cloud.fullname" .) .Values.secret.existingSecret }}
{{- end }}

{{/* An optional variable read from the Secret; call with (dict "root" $ "key" "TANVO_..."). */}}
{{- define "tanvo-cloud.secretEnv" -}}
- name: {{ .key }}
  valueFrom:
    secretKeyRef:
      name: {{ include "tanvo-cloud.secretName" .root }}
      key: {{ .key }}
      optional: true
{{- end }}

{{/* The pod settings shared by the components. */}}
{{- define "tanvo-cloud.podSpec" -}}
{{- with .Values.imagePullSecrets }}
imagePullSecrets:
  {{- toYaml . | nindent 2 }}
{{- end }}
securityContext:
  {{- toYaml .Values.podSecurityContext | nindent 2 }}
{{- with .Values.nodeSelector }}
nodeSelector:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .Values.tolerations }}
tolerations:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .Values.affinity }}
affinity:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}

{{/* The common variables: the log level and OTel. */}}
{{- define "tanvo-cloud.commonEnv" -}}
- name: TANVO_LOG_LEVEL
  value: {{ .Values.logLevel | quote }}
{{- range $k, $v := .Values.otel }}
- name: {{ $k }}
  value: {{ $v | toString | quote }}
{{- end }}
{{- end }}
