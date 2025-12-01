{{- define "slog-helm-demo.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "slog-helm-demo.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- $name := default .Chart.Name .Values.nameOverride -}}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}

{{- define "slog-helm-demo.labels" -}}
app.kubernetes.io/name: {{ include "slog-helm-demo.name" . }}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{- define "slog-helm-demo.mongoName" -}}
{{ printf "%s-mongo" (include "slog-helm-demo.fullname" .) | trunc 63 | trimSuffix "-" }}
{{- end -}}

{{- define "slog-helm-demo.serviceBusName" -}}
{{ printf "%s-servicebus" (include "slog-helm-demo.fullname" .) | trunc 63 | trimSuffix "-" }}
{{- end -}}

{{- define "slog-helm-demo.serviceBusSecretName" -}}
{{ printf "%s-secrets" (include "slog-helm-demo.serviceBusName" .) | trunc 63 | trimSuffix "-" }}
{{- end -}}
