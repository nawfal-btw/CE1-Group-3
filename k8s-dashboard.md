# Kubernetes Dashboard

Replace `<PUBLIC_IP_SERVER>` with the master public IP.

---

## 1. SSH to master

**machine: Mac**

```bash
cd "/Users/konstantinosvakalis/Documents/aalborg /project /CE1-Group-3"
ssh -i terraform_emergency/ce1-lab-key.pem ubuntu@<PUBLIC_IP_SERVER>
```

---

## 2. Install Helm

**machine: virtual Ubuntu AWS**

```bash
HELM_BUILDKITE_APT_KEY_ID="DDF78C3E6EBB2D2CC223C95C62BA89D07698DBC6"

sudo apt-get install curl gpg --yes

curl -fsSL https://packages.buildkite.com/helm-linux/helm-debian/gpgkey > "${TMPDIR:-/tmp}/helm.asc"

if [ "$(gpg --import --import-options=show-only --with-colons "${TMPDIR:-/tmp}/helm.asc" \
        | awk -F: '$1 == "fpr" {print $10}' | head -n 1)" != "${HELM_BUILDKITE_APT_KEY_ID}" ]; then
    echo "ERROR: Unexpected Helm APT key ID: potential key compromise"
    exit 1
fi

sudo rm -f /etc/apt/sources.list.d/helm-stable-debian.list /usr/share/keyrings/helm.gpg
sudo install -m 0644 -Dt /etc/apt/keyrings/ "${TMPDIR:-/tmp}/helm.asc"

sudo tee /etc/apt/sources.list.d/helm-stable-debian.sources > /dev/null <<EOF
Types: deb
URIs: https://packages.buildkite.com/helm-linux/helm-debian/any/
Suites: any
Components: main
Signed-By: /etc/apt/keyrings/helm.asc
EOF

sudo apt-get update
sudo apt-get install helm
helm version
```

---

## 3. Install Dashboard

**machine: virtual Ubuntu AWS**

```bash
export KUBECONFIG=~/.kube/config

helm repo add kubernetes-dashboard https://kubernetes-retired.github.io/dashboard/
helm repo update

helm upgrade --install kubernetes-dashboard kubernetes-dashboard/kubernetes-dashboard \
  --create-namespace \
  --namespace kubernetes-dashboard \
  --version 7.14.0

kubectl -n kubernetes-dashboard get pods
```

---

## 4. Port-forward (browser access)

**machine: Mac** (leave open)

```bash
cd "/Users/konstantinosvakalis/Documents/aalborg /project /CE1-Group-3"

ssh -i terraform_emergency/ce1-lab-key.pem \
  -L 8443:127.0.0.1:8443 \
  ubuntu@<PUBLIC_IP_SERVER> \
  "export KUBECONFIG=\$HOME/.kube/config; kubectl -n kubernetes-dashboard port-forward --address 127.0.0.1 svc/kubernetes-dashboard-kong-proxy 8443:443"
```

Browser: `https://localhost:8443`

---

## 5. Get token

**machine: Mac** → SSH to master (second terminal)

```bash
ssh -i terraform_emergency/ce1-lab-key.pem ubuntu@<PUBLIC_IP_SERVER>
```

**machine: virtual Ubuntu AWS**

```bash
export KUBECONFIG=~/.kube/config

kubectl create serviceaccount dashboard-admin -n kubernetes-dashboard

kubectl create clusterrolebinding dashboard-admin \
  --clusterrole=cluster-admin \
  --serviceaccount=kubernetes-dashboard:dashboard-admin

kubectl -n kubernetes-dashboard create token dashboard-admin
```

Paste token in the Dashboard login page.
