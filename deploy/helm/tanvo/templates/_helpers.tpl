{{/* The chart's name. */}}
{{- define "tanvo.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/* The release's resource name prefix. */}}
{{- define "tanvo.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else if contains (include "tanvo.name" .) .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name (include "tanvo.name" .) | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}

{{/* The labels of every resource. */}}
{{- define "tanvo.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" }}
app.kubernetes.io/name: {{ include "tanvo.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- with .Values.cell.id }}
tanvo.xyz/cell: {{ . | quote }}
{{- end }}
{{- with .Values.cell.region }}
tanvo.xyz/region: {{ . | quote }}
{{- end }}
{{- end }}

{{/* The selector labels of a component; call with (dict "root" $ "component" "api"). */}}
{{- define "tanvo.selectorLabels" -}}
app.kubernetes.io/name: {{ include "tanvo.name" .root }}
app.kubernetes.io/instance: {{ .root.Release.Name }}
app.kubernetes.io/component: {{ .component }}
{{- end }}

{{/* The tanvo image. */}}
{{- define "tanvo.image" -}}
{{ .Values.image.repository }}:{{ .Values.image.tag | default .Chart.AppVersion }}
{{- end }}

{{/* The service account. */}}
{{- define "tanvo.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "tanvo.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{/* The Secret holding the TANVO_* secrets; call with (dict "root" $ "suffix" ""). */}}
{{- define "tanvo.secretName" -}}
{{- if .root.Values.secret.existingSecret }}
{{- .root.Values.secret.existingSecret }}
{{- else }}
{{- printf "%s%s" (include "tanvo.fullname" .root) .suffix }}
{{- end }}
{{- end }}

{{/*
The TANVO_* settings without secrets: config, the cell's identity and,
for a cell on shared regional clusters, its prefixes.
*/}}
{{- define "tanvo.config" -}}
{{- $c := deepCopy .Values.config }}
{{- with .Values.cell.id }}
{{- $_ := set $c "TANVO_CELL_ID" . }}
{{- if $.Values.cell.shared }}
{{- $_ := set $c "TANVO_KAFKA_TOPIC_PREFIX" (get $c "TANVO_KAFKA_TOPIC_PREFIX" | default (printf "cell-%s." .)) }}
{{- $_ := set $c "TANVO_KAFKA_CONSUMER_GROUP_PREFIX" (get $c "TANVO_KAFKA_CONSUMER_GROUP_PREFIX" | default (printf "cell-%s." .)) }}
{{- $_ := set $c "TANVO_CACHE_PREFIX" (get $c "TANVO_CACHE_PREFIX" | default (printf "cell-%s:" .)) }}
{{- $_ := set $c "TANVO_BLOB_PREFIX" (get $c "TANVO_BLOB_PREFIX" | default (printf "cell-%s/" .)) }}
{{- end }}
{{- else }}
{{- if .Values.cell.shared }}
{{- fail "cell.shared needs cell.id" }}
{{- end }}
{{- end }}
{{- with .Values.cell.region }}
{{- $_ := set $c "TANVO_REGION" . }}
{{- end }}
{{- if .Values.migrate.enabled }}
{{- $_ := set $c "TANVO_MIGRATE_ON_START" "false" }}
{{- end }}
{{- range $k, $v := $c }}
{{ $k }}: {{ $v | toString | quote }}
{{- end }}
{{- end }}

{{/* The environment of a tanvo container; call with (dict "root" $ "suffix" ""). */}}
{{- define "tanvo.envFrom" -}}
- configMapRef:
    name: {{ include "tanvo.fullname" .root }}{{ .suffix }}
- secretRef:
    name: {{ include "tanvo.secretName" . }}
{{- end }}

{{/* The pod settings every tanvo pod shares. */}}
{{- define "tanvo.podSpec" -}}
serviceAccountName: {{ include "tanvo.serviceAccountName" . }}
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

{{/* The environment variables every tanvo container shares. */}}
{{- define "tanvo.env" -}}
- name: HOME
  value: /tmp
{{- with .Values.extraEnv }}
{{ toYaml . }}
{{- end }}
{{- end }}

{{/*
A Deployment of tanvo serve; call with (dict "root" $ "component" "api"
"role" "api" "spec" .Values.api "queues" list).
*/}}
{{- define "tanvo.deployment" -}}
{{- $root := .root }}
apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ include "tanvo.fullname" $root }}-{{ .component }}
  labels:
    {{- include "tanvo.labels" $root | nindent 4 }}
    app.kubernetes.io/component: {{ .component }}
spec:
  {{- if not (dig "autoscaling" "enabled" false .spec) }}
  replicas: {{ .spec.replicas }}
  {{- end }}
  selector:
    matchLabels:
      {{- include "tanvo.selectorLabels" (dict "root" $root "component" .component) | nindent 6 }}
  template:
    metadata:
      annotations:
        checksum/config: {{ include "tanvo.config" $root | sha256sum }}
        checksum/secret: {{ toJson $root.Values.secret | sha256sum }}
        {{- with $root.Values.podAnnotations }}
        {{- toYaml . | nindent 8 }}
        {{- end }}
      labels:
        {{- include "tanvo.labels" $root | nindent 8 }}
        {{- include "tanvo.selectorLabels" (dict "root" $root "component" .component) | nindent 8 }}
        {{- with $root.Values.podLabels }}
        {{- toYaml . | nindent 8 }}
        {{- end }}
    spec:
      {{- include "tanvo.podSpec" $root | nindent 6 }}
      terminationGracePeriodSeconds: {{ $root.Values.terminationGracePeriodSeconds }}
      {{- if $root.Values.topologySpreadConstraints }}
      topologySpreadConstraints:
        {{- tpl (toYaml $root.Values.topologySpreadConstraints) $root | nindent 8 }}
      {{- else }}
      topologySpreadConstraints:
        - maxSkew: 1
          topologyKey: topology.kubernetes.io/zone
          whenUnsatisfiable: ScheduleAnyway
          labelSelector:
            matchLabels:
              {{- include "tanvo.selectorLabels" (dict "root" $root "component" .component) | nindent 14 }}
      {{- end }}
      containers:
        - name: tanvo
          image: {{ include "tanvo.image" $root }}
          imagePullPolicy: {{ $root.Values.image.pullPolicy }}
          args: ["serve", "--role", {{ .role | quote }}]
          envFrom:
            {{- include "tanvo.envFrom" (dict "root" $root "suffix" "") | nindent 12 }}
          env:
            {{- include "tanvo.env" $root | nindent 12 }}
            {{- with .queues }}
            - name: TANVO_WORKER_QUEUES
              value: {{ join "," . | quote }}
            {{- end }}
          ports:
            - name: http
              containerPort: 8080
          livenessProbe:
            httpGet: { path: /healthz, port: http }
            periodSeconds: 10
            failureThreshold: 6
          readinessProbe:
            httpGet: { path: /readyz, port: http }
            periodSeconds: 5
            failureThreshold: 3
          startupProbe:
            httpGet: { path: /healthz, port: http }
            periodSeconds: 2
            failureThreshold: 150
          resources:
            {{- toYaml .spec.resources | nindent 12 }}
          securityContext:
            {{- toYaml $root.Values.securityContext | nindent 12 }}
          volumeMounts:
            - name: tmp
              mountPath: /tmp
      volumes:
        - name: tmp
          emptyDir: {}
{{- end }}

{{/* A HorizontalPodAutoscaler for a component, when its autoscaling is enabled. */}}
{{- define "tanvo.hpa" -}}
{{- if dig "autoscaling" "enabled" false .spec }}
---
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: {{ include "tanvo.fullname" .root }}-{{ .component }}
  labels:
    {{- include "tanvo.labels" .root | nindent 4 }}
    app.kubernetes.io/component: {{ .component }}
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: {{ include "tanvo.fullname" .root }}-{{ .component }}
  minReplicas: {{ .spec.autoscaling.minReplicas }}
  maxReplicas: {{ .spec.autoscaling.maxReplicas }}
  metrics:
    - type: Resource
      resource:
        name: cpu
        target:
          type: Utilization
          averageUtilization: {{ .spec.autoscaling.targetCPUUtilizationPercentage }}
{{- end }}
{{- end }}

{{/*
An Ingress to a component's Service, when enabled; call with (dict "root"
$ "component" "api" "ingress" .Values.api.ingress).
*/}}
{{- define "tanvo.ingress" -}}
{{- if .ingress.enabled }}
{{- $name := printf "%s-%s" (include "tanvo.fullname" .root) .component }}
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: {{ $name }}
  labels:
    {{- include "tanvo.labels" .root | nindent 4 }}
    app.kubernetes.io/component: {{ .component }}
  {{- with .ingress.annotations }}
  annotations:
    {{- toYaml . | nindent 4 }}
  {{- end }}
spec:
  {{- with .ingress.className }}
  ingressClassName: {{ . }}
  {{- end }}
  {{- with .ingress.tls }}
  tls:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  rules:
    {{- range .ingress.hosts }}
    - host: {{ .host | quote }}
      http:
        paths:
          {{- range .paths }}
          - path: {{ .path }}
            pathType: {{ .pathType }}
            backend:
              service:
                name: {{ $name }}
                port:
                  name: http
          {{- end }}
    {{- end }}
{{- end }}
{{- end }}

{{/* The web console's image. */}}
{{- define "tanvo.webImage" -}}
{{ .Values.web.image.repository }}:{{ .Values.web.image.tag | default .Chart.AppVersion }}
{{- end }}
