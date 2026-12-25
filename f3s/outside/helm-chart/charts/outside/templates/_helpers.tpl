{{/* Resource name: the release name, so two releases do not collide. */}}
{{- define "outside.name" -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "outside.labels" -}}
app.kubernetes.io/name: outside
app.kubernetes.io/instance: {{ .Release.Name | quote }}
{{- end -}}

{{/* Image reference: a digest wins over the tag. */}}
{{- define "outside.image" -}}
{{- if .Values.image.digest -}}
{{ .Values.image.repository }}@{{ .Values.image.digest }}
{{- else -}}
{{ .Values.image.repository }}:{{ .Values.image.tag }}
{{- end -}}
{{- end -}}
