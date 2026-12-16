# kubeadm upgrade procedure

Generic procedure used for every upgrade in this folder. Each
`Upgrade-vX.Y.Z.md` file records a specific run.

Rules (from the kubeadm upgrade docs):

- Upgrade one minor version at a time (1.34 -> 1.35, never 1.34 -> 1.36).
- Control-plane first, then workers one at a time.
- kubelet must never be newer than kube-apiserver.

# 1. Upgrade kubeadm on the control-plane

```bash
curl -LO https://dl.k8s.io/release/vX.Y.Z/bin/linux/amd64/kubeadm
sudo install -m 0755 kubeadm /usr/local/bin/kubeadm
kubeadm version
```

# 2. Plan

```bash
sudo kubeadm upgrade plan
```

# 3. Apply on the control-plane

```bash
sudo kubeadm upgrade apply vX.Y.Z
```

# 4. Upgrade kubelet and kubectl on the control-plane

```bash
# from the control-plane
kubectl drain control-plane --ignore-daemonsets --delete-emptydir-data

curl -LO https://dl.k8s.io/release/vX.Y.Z/bin/linux/amd64/kubelet
curl -LO https://dl.k8s.io/release/vX.Y.Z/bin/linux/amd64/kubectl
sudo install -m 0755 kubelet kubectl /usr/local/bin/
sudo systemctl daemon-reload
sudo systemctl restart kubelet

kubectl uncordon control-plane
```

# 5. Upgrade worker nodes (one at a time)

## worker-node-01

```bash
# [control-plane] evict workloads
kubectl drain worker-node-01 --ignore-daemonsets --delete-emptydir-data

# [worker-node-01] upgrade kubeadm, then the local kubelet config
curl -LO https://dl.k8s.io/release/vX.Y.Z/bin/linux/amd64/kubeadm
sudo install -m 0755 kubeadm /usr/local/bin/kubeadm
sudo kubeadm upgrade node

# [worker-node-01] upgrade kubelet and kubectl
curl -LO https://dl.k8s.io/release/vX.Y.Z/bin/linux/amd64/kubelet
curl -LO https://dl.k8s.io/release/vX.Y.Z/bin/linux/amd64/kubectl
sudo install -m 0755 kubelet kubectl /usr/local/bin/
sudo systemctl daemon-reload
sudo systemctl restart kubelet

# [control-plane] bring the node back
kubectl uncordon worker-node-01
```

## worker-node-02

```bash
# [control-plane] evict workloads
kubectl drain worker-node-02 --ignore-daemonsets --delete-emptydir-data

# [worker-node-02] upgrade kubeadm, then the local kubelet config
curl -LO https://dl.k8s.io/release/vX.Y.Z/bin/linux/amd64/kubeadm
sudo install -m 0755 kubeadm /usr/local/bin/kubeadm
sudo kubeadm upgrade node

# [worker-node-02] upgrade kubelet and kubectl
curl -LO https://dl.k8s.io/release/vX.Y.Z/bin/linux/amd64/kubelet
curl -LO https://dl.k8s.io/release/vX.Y.Z/bin/linux/amd64/kubectl
sudo install -m 0755 kubelet kubectl /usr/local/bin/
sudo systemctl daemon-reload
sudo systemctl restart kubelet

# [control-plane] bring the node back
kubectl uncordon worker-node-02
```

# 6. Verify

```bash
kubectl get nodes -o wide   # every node should report the new version and Ready
```
