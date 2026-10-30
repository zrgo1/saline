#!/bin/bash
# Turns a new Amazon Linux server into a one-node Kubernetes cluster. Terraform
# fills in the names in braces. The log is /var/log/cloud-init-output.log.
# shellcheck disable=SC2154
set -euo pipefail

K3S_VERSION=v1.37.4+k3s1
K3S_INSTALLER_SHA256=ed01f89fd977bf20ac1516bbebf8370bf3ddbaa55dac8aba610956a4c78cc00b
ECR_HELPER=https://artifacts.k8s.io/binaries/cloud-provider-aws/v1.37.1/linux/arm64/ecr-credential-provider-linux-arm64
ECR_HELPER_SHA256=594994e2369af0b0c860b8cbf4c00ed77f6eed5e3789a188b40d71a016b4191a

# download URL SHA256 FILE
download() {
  curl -sSfL --retry 5 --retry-all-errors -o "$3" "$1"
  echo "$2  $3" | sha256sum --check --quiet
}

# Kubernetes asks this helper for a password whenever it pulls one of our images.
helper=/var/lib/rancher/credentialprovider
mkdir -p "$helper/bin"
download "$ECR_HELPER" "$ECR_HELPER_SHA256" "$helper/bin/ecr-credential-provider"
chmod 755 "$helper/bin/ecr-credential-provider"
cat > "$helper/config.yaml" <<'YAML'
apiVersion: kubelet.config.k8s.io/v1
kind: CredentialProviderConfig
providers:
  - name: ecr-credential-provider
    apiVersion: credentialprovider.kubelet.k8s.io/v1
    matchImages: ["${registry}"]
    defaultCacheDuration: 6h
YAML

mkdir -p /etc/rancher/k3s
cat > /etc/rancher/k3s/config.yaml <<'YAML'
write-kubeconfig-mode: "0600"
secrets-encryption: true
YAML
# Settings for the web server that comes with k3s.
mkdir -p /var/lib/rancher/k3s/server/manifests
cat > /var/lib/rancher/k3s/server/manifests/traefik-config.yaml <<'YAML'
apiVersion: helm.cattle.io/v1
kind: HelmChartConfig
metadata: {name: traefik, namespace: kube-system}
spec:
  valuesContent: |
    # Without this, all visitors seem to have one address, and share its limit.
    service: {spec: {externalTrafficPolicy: Local}}
    # The delay lets a restarted Traefik take over port 443 before Let's Encrypt
    # checks it. A first certificate that fails is not tried again.
    # With the default key, RSA4096, 55 new connections a second fill both CPUs.
    certificatesResolvers:
      letsencrypt: {acme: {tlsChallenge: {delay: 30}, keyType: EC256, storage: /data/acme.json}}
    persistence: {enabled: true}
YAML
download "https://raw.githubusercontent.com/k3s-io/k3s/$K3S_VERSION/install.sh" "$K3S_INSTALLER_SHA256" /root/install-k3s.sh
# Amazon Linux does not enforce SELinux by default, and k3s has no package for it.
INSTALL_K3S_VERSION=$K3S_VERSION INSTALL_K3S_SKIP_SELINUX_RPM=true sh /root/install-k3s.sh

kubectl=/usr/local/bin/kubectl
# This fails until the server has added itself as a node.
until $kubectl wait --for=condition=Ready node --all --timeout=60s; do sleep 2; done

password() {
  aws ssm get-parameter --region "${region}" --name "/saline/database/$1-password" --with-decryption --query Parameter.Value --output text
}
# In variables first, so that a failure stops the script.
admin=$(password admin)
reader=$(password reader)
$kubectl create namespace saline
$kubectl apply -n saline -f - <<YAML
apiVersion: v1
kind: Secret
metadata: {name: saline-database}
stringData:
  admin-password: "$admin"
  reader-password: "$reader"
YAML

# Argo CD keeps the cluster the same as the production branch.
$kubectl create namespace argocd
if key=$(aws ssm get-parameter --region "${region}" --name /saline/github/deploy-key --with-decryption --query Parameter.Value --output text); then
  $kubectl create secret generic saline-repository -n argocd --from-literal=type=git \
    --from-literal=url="${repository}" --from-file=sshPrivateKey=/dev/stdin <<< "$key"
  $kubectl label secret saline-repository -n argocd argocd.argoproj.io/secret-type=repository
fi
cat > /var/lib/rancher/k3s/server/manifests/argocd.yaml <<'YAML'
apiVersion: helm.cattle.io/v1
kind: HelmChart
metadata: {name: argocd, namespace: kube-system}
spec:
  repo: https://argoproj.github.io/argo-helm
  chart: argo-cd
  version: 10.20.14
  targetNamespace: argocd
  # Parts for several users, clusters and messages are left out.
  valuesContent: |
    dex: {enabled: false}
    notifications: {enabled: false}
    applicationSet: {replicas: 0}
YAML
until $kubectl wait --for=condition=Established crd/applications.argoproj.io --timeout=60s; do sleep 2; done
$kubectl apply -f - <<'YAML'
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata: {name: saline, namespace: argocd}
spec:
  project: default
  source:
    repoURL: ${repository}
    targetRevision: production
    path: chart
    helm: {valueFiles: [images.yaml]}
  destination: {server: https://kubernetes.default.svc, namespace: saline}
  syncPolicy:
    automated: {prune: true, selfHeal: true}
    syncOptions: [ServerSideApply=true]
YAML

# Loads the papers from S3, now and whenever a new copy is uploaded.
cat > /usr/local/bin/saline-load <<'SCRIPT'
#!/bin/bash
set -euo pipefail
bucket=${bucket} object=saline.dump region=${region}
psql() { /usr/local/bin/kubectl exec -i -n saline saline-database-0 -- psql -q -v ON_ERROR_STOP=1 -U saline "$@"; }

if ! version=$(aws s3api head-object --region $region --bucket $bucket --key $object --query ETag --output text); then
  echo "There is no copy of the database in S3 yet, or it cannot be read."
  exit
fi
# On a new server, the database may still be on its way.
for condition in create condition=Ready; do
  /usr/local/bin/kubectl wait -n saline --for=$condition pod/saline-database-0 --timeout=15m
done
# The copy that was loaded last is noted on the database itself.
loaded=$(psql -d postgres -Atc "SELECT shobj_description(oid, 'pg_database') FROM pg_database WHERE datname = 'saline'")
if [ "$loaded" = "$version" ]; then exit; fi

echo "Loading $version"
psql -d postgres -c 'DROP DATABASE IF EXISTS saline_next' -c 'CREATE DATABASE saline_next'
aws s3 cp --region $region --quiet "s3://$bucket/$object" - |
  /usr/local/bin/kubectl exec -i -n saline saline-database-0 -- pg_restore -U saline -d saline_next --no-owner --exit-on-error
psql -d saline_next -c 'VACUUM ANALYZE'
# Searches use the old papers until here, and fail for a moment now.
psql -d postgres -c 'DROP DATABASE IF EXISTS saline WITH (FORCE)' -c 'ALTER DATABASE saline_next RENAME TO saline' \
  -c "COMMENT ON DATABASE saline IS '$version'"
# The copy may come from an older program. New pods update its tables.
/usr/local/bin/kubectl rollout restart -n saline deployment/saline-api
echo "Loaded $version"
SCRIPT
chmod 755 /usr/local/bin/saline-load
cat > /etc/systemd/system/saline-load.service <<'UNIT'
[Unit]
Description=Load new papers from S3
[Service]
Type=oneshot
ExecStart=/usr/local/bin/saline-load
UNIT
cat > /etc/systemd/system/saline-load.timer <<'UNIT'
[Unit]
Description=Look for new papers in S3
[Timer]
OnActiveSec=1min
OnUnitInactiveSec=5min
[Install]
WantedBy=timers.target
UNIT
systemctl daemon-reload
systemctl enable --now saline-load.timer
echo "The server is ready."
