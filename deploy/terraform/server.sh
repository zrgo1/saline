#!/bin/bash
# Turns a new Amazon Linux server into a one-node Kubernetes cluster. Terraform
# fills in the region and the registry. The log is /var/log/cloud-init-output.log.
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
echo "The server is ready."
