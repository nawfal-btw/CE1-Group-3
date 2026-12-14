# Ansible Tutorial

Official getting started notes.

Docs: https://docs.ansible.com/projects/ansible/latest/getting_started/

---

## 1. Install Ansible

```bash
pip install ansible
```
Install Ansible.

```bash
ansible --version
```
Show installed Ansible version.

---

## 2. Project folder

```bash
mkdir ansible_quickstart && cd ansible_quickstart
```
Create and enter the project directory.

---

## 3. SSH access (required before Ansible works)

```bash
ssh-keygen -t ed25519 -N "" -f ~/.ssh/id_ed25519
```
Generate SSH key pair.

```bash
ssh-copy-id -i ~/.ssh/id_ed25519.pub kvakalis@192.168.2.12
```
Copy public key to the VM (password once).

```bash
ssh kvakalis@192.168.2.12
```
Test SSH login manually.

---

## 4. Inventory (`inventory.ini`)

```ini
[kvakalis]
192.168.2.12
```
Group name + host IP (use Tailscale IP later if you connect that way).

---

## 5. Check inventory and connection

```bash
ansible-inventory -i inventory.ini --list
```
Show inventory as Ansible sees it (JSON).

```bash
ansible kvakalis -m ping -i inventory.ini -u kvakalis
```
Ad-hoc ping module — checks SSH + Ansible reachability (`pong` = OK).

---

## 6. Hello World playbook

```bash
ansible-playbook playbooks/hello_world.yaml
```
Run a simple ping + debug playbook.

---

## 7. Install Galaxy collections

```bash
ansible-galaxy collection install -r requirements.yml
```
Download collections listed in `requirements.yml` (Tailscale, k3s, …).

---

## 8. Tailscale setup

```bash
ansible-playbook playbooks/tailscale_setup.yaml --ask-vault-pass --ask-become-pass
```
Install Tailscale and join the network. Needs vault password (encrypted `tailscale_authkey`) and sudo password.

Encrypt the key (once):

```bash
ansible-vault encrypt_string 'tskey-auth-...' --name 'tailscale_authkey'
```
Put the output in `group_vars/all.yml`.

---

## 9. k3s setup (master)

```bash
ansible-playbook -i inventory_k3s.yml playbooks/k3s_setup.yaml --ask-vault-pass --ask-become-pass
```
Set up k3s on the master node from `inventory_k3s.yml`. Needs the cluster token (vault-encrypted in that inventory) and sudo password.

Generate a token (once):

```bash
openssl rand -hex 32
ansible-vault encrypt_string 'YOUR_TOKEN' --name 'token'
```
Put the vault block in `inventory_k3s.yml` as `token`.

Add workers later under `agent:` in `inventory_k3s.yml`, then re-run the same command.

---

## Quick command list

```bash
pip install ansible
ansible --version
mkdir ansible_quickstart && cd ansible_quickstart
ssh-keygen -t ed25519 -N "" -f ~/.ssh/id_ed25519
ssh-copy-id -i ~/.ssh/id_ed25519.pub kvakalis@192.168.2.12
ansible-inventory -i inventory.ini --list
ansible kvakalis -m ping -i inventory.ini -u kvakalis
ansible-galaxy collection install -r requirements.yml
ansible-playbook playbooks/tailscale_setup.yaml --ask-vault-pass --ask-become-pass
ansible-playbook -i inventory_k3s.yml playbooks/k3s_setup.yaml --ask-vault-pass --ask-become-pass
```
