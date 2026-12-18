# enable sudoers

sudo apt-get install vim -y
sudo vim /etc/sudoers.d/shp
shp ALL=(ALL) NOPASSWD: ALL

# kubeadm init (control-plane)

sudo kubeadm init --config init.yaml

# kubeadm init (worker-node)

sudo kubeadm join --config join.yaml

## Create a new join token

Bootstrap tokens expire after 24h by default. If `kubeadm join` fails with an expired/invalid token, create a new one on the control-plane node:

```bash
# list existing tokens (and their expiry)
sudo kubeadm token list

# create a new token and print the full join command
sudo kubeadm token create --print-join-command
# output: kubeadm join k8s.satriashp.site:6443 --token <token> --discovery-token-ca-cert-hash sha256:<hash>

# optional: custom TTL (0 = never expires, not recommended)
sudo kubeadm token create --ttl 2h --print-join-command
```

Then put the new `token` and `caCertHashes` values into `join.yaml`.

The CA cert hash doesn't change unless the cluster CA is regenerated. To get it on its own:

```bash
openssl x509 -pubkey -in /etc/kubernetes/pki/ca.crt \
  | openssl rsa -pubin -outform der 2>/dev/null \
  | openssl dgst -sha256 -hex | sed 's/^.* /sha256:/'
```

Delete a token when it's no longer needed:

```bash
sudo kubeadm token delete <token>
```

## Approve kubelet CSR (Certificate Signing Requests)

Test connection to kubernetes cluster, then approve CSR request from kubelet

```bash
# test connection
export KUBECONFIG=/etc/kubernetes/admin.conf
kubectl cluster-info

# Approve kubelet CSR
kubectl get csr --no-headers \
  | awk '$3=="kubernetes.io/kubelet-serving" && $6=="Pending" {print $1}' \
  | xargs kubectl certificate approve
```

## Install CNI

Install a Container Network Interface (CNI) plugin. Example using cilium(ref):

```bash
# via cilium cli
export KUBECONFIG=~/.kube/admin.conf
kubectl cluster-info

cilium install 1.20.1 --set ipam.operator.clusterPoolIPv4PodCIDRList="10.244.0.0/16"
```

helm install cilium oci://quay.io/cilium/charts/cilium 1.20.1 --namespace kube-system --values /home/shp/Learns/bare-metal/kubeadm/cilium-values.yaml
