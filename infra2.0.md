# Infra 2.0 — Terraform + Ansible (k3s) + Dashboard

Runbook of the commands we used.  
Each block is labeled with **machine** = where the command runs.

---

## 0. AWS login (once / when session expires)

**machine: Mac**

```bash
aws login --profile ce1-lab
export AWS_PROFILE=ce1-lab
aws sts get-caller-identity
```

For every new terminal:

```bash
export AWS_PROFILE=ce1-lab
```

---

## 1. Terraform — 3 VMs on the same VPC

**machine: Mac**

```bash
cd terraform_emergency

terraform init
terraform plan
terraform apply
```

Outputs (IPs):

```bash
terraform output public_ips
terraform output private_ips
```

- **public_ips** → hosts in the Ansible inventory (1st = server/master, 2nd+3rd = agents)
- **private_ips** → 1st = `api_endpoint` in the inventory

SSH key (created by Terraform):

```text
terraform_emergency/ce1-lab-key.pem
```

Quick SSH check to the master:

```bash
ssh -i ce1-lab-key.pem ubuntu@<PUBLIC_IP_SERVER>
```

---

## 2. Ansible — install k3s

**machine: Mac**

### 2.1 Inventory

Edit `ansible_final/inventory_k3s.yaml` and paste the IPs from Terraform:

```yaml
k3s_cluster:
  children:
    server:
      hosts:
        <PUBLIC_IP_1>:          # master
    agent:
      hosts:
        <PUBLIC_IP_2>:
        <PUBLIC_IP_3>:
  vars:
    ansible_port: 22
    ansible_user: ubuntu
    k3s_version: v1.31.12+k3s1
    api_endpoint: "<PRIVATE_IP_1>"   # server private IP
```

Example (current lab):

```text
server:        18.185.177.151
agents:        18.184.178.27 , 63.183.216.71
api_endpoint:  10.0.1.119
```

Important security group rules (Terraform `main.tf`): open **22 (SSH)** and **6443 (k3s API)**.

### 2.2 Install Ansible (if missing)

**machine: Mac**

```bash
brew install ansible
ansible --version
```

### 2.3 Collection + playbook

**machine: Mac**

```bash
cd ansible_final

ansible-galaxy collection install -r requirements.yml

ansible all -m ping

ansible-playbook site.yml
```

`site.yml` imports `k3s.orchestration.site` (k3s-ansible).

If agent start hangs (old `--server` URL), stop agents and re-run:

```bash
ansible agent -b -m systemd -a "name=k3s-agent state=stopped"
ansible-playbook site.yml
```

---

## 3. Verify the cluster (k3s / kubectl)

**machine: Mac** → SSH to master

```bash
cd ansible_final
ssh -i ../terraform_emergency/ce1-lab-key.pem ubuntu@<PUBLIC_IP_SERVER>
```

**machine: virtual Ubuntu AWS** (inside SSH)

```bash
kubectl get nodes
kubectl get pods -A
```

If needed:

```bash
sudo k3s kubectl get nodes
```

Expect **3 nodes** in `Ready`.

---

## 4. Kubernetes Dashboard (Helm)

**machine: virtual Ubuntu AWS** (on the master, after SSH)

### 4.1 Install Helm

```bash
curl https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-3 | bash
helm version
```

### 4.2 Install Dashboard

```bash
helm repo add kubernetes-dashboard https://kubernetes.github.io/dashboard/
helm repo update

helm upgrade --install kubernetes-dashboard kubernetes-dashboard/kubernetes-dashboard \
  --create-namespace \
  --namespace kubernetes-dashboard
```

Check:

```bash
kubectl get pods -n kubernetes-dashboard
```

### 4.3 Admin token (login)

**machine: virtual Ubuntu AWS**

```bash
kubectl create serviceaccount dashboard-admin -n kubernetes-dashboard

kubectl create clusterrolebinding dashboard-admin \
  --clusterrole=cluster-admin \
  --serviceaccount=kubernetes-dashboard:dashboard-admin

kubectl -n kubernetes-dashboard create token dashboard-admin
```

Copy the token.

### 4.4 Browser from the Mac (tunnel)

**machine: Mac** (new terminal)

```bash
ssh -i terraform_emergency/ce1-lab-key.pem -L 8001:127.0.0.1:8001 ubuntu@<PUBLIC_IP_SERVER>
```

**machine: virtual Ubuntu AWS** (inside that SSH session)

```bash
kubectl proxy
```

On the **Mac** browser:

```text
http://localhost:8001/api/v1/namespaces/kubernetes-dashboard/services/https:kubernetes-dashboard:/proxy/
```

Login → **Token** → paste the token.

---

