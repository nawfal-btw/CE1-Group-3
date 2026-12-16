# Keycloak (k8s)

Apply order:

```bash
# 1) secrets + config
kubectl apply -f k8s/keycloak/keycloak-database-secret.yaml
kubectl apply -f k8s/keycloak/keycloak-bootstrap-secret.yaml
kubectl apply -f k8s/keycloak/keycloak-client-secret.yaml
kubectl apply -f k8s/keycloak/keycloak-fixtures-secret.yaml
kubectl apply -f k8s/keycloak/keycloak-auth-config.yaml

# 2) realm import (from apps, not committed as Secret YAML)
kubectl create secret generic keycloak-realm \
  --from-file=emergency-realm.json=apps/keycloak/config/emergency-realm.json \
  --dry-run=client -o yaml | kubectl apply -f -

# 3) DB then Keycloak
kubectl apply -f k8s/keycloak/keycloak-postgres.yaml
kubectl apply -f k8s/keycloak/keycloak.yaml

kubectl get pods -l 'app in (keycloak,keycloak-postgres)'
```
