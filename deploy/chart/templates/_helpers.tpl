{{- define "saline.labels" -}}
app.kubernetes.io/name: saline
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "saline.podSecurity" -}}
automountServiceAccountToken: false
securityContext:
  runAsNonRoot: true
  runAsUser: 65532
  runAsGroup: 65532
  seccompProfile: {type: RuntimeDefault}
{{- end }}

{{/* Takes the root context, a user, and the key of its password. */}}
{{- define "saline.databaseURL" -}}
{{- $root := index . 0 -}}
- name: DATABASE_PASSWORD
  valueFrom:
    secretKeyRef: {name: {{ $root.Values.databaseSecret }}, key: {{ index . 2 }}}
- name: SALINE_DATABASE_URL
  value: postgres://{{ index . 1 }}:$(DATABASE_PASSWORD)@{{ $root.Release.Name }}-database/saline
{{- end }}

{{- define "saline.containerSecurity" -}}
securityContext:
  allowPrivilegeEscalation: false
  readOnlyRootFilesystem: true
  capabilities: {drop: [ALL]}
{{- end }}
