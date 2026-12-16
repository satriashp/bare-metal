# Upgrade notes: v1.35.3 -> v1.35.9

> Patch upgrade within the v1.35 series. Command output was not captured
> for this run; see `Upgrade-v1.35.3.md` for representative output.

# 1. Upgrade kubeadm on the control-plane

```bash
curl -LO https://dl.k8s.io/release/v1.35.9/bin/linux/amd64/kubeadm
sudo install -m 0755 kubeadm /usr/local/bin/kubeadm
kubeadm version
```

# 2. Plan

```bash
sudo kubeadm upgrade plan
```

# 3. Apply on the control-plane

```bash
sudo kubeadm upgrade apply v1.35.9
```

# 4. Upgrade kubelet and kubectl on the control-plane

```bash
# from the control-plane
kubectl drain control-plane --ignore-daemonsets --delete-emptydir-data

curl -LO https://dl.k8s.io/release/v1.35.9/bin/linux/amd64/kubelet
curl -LO https://dl.k8s.io/release/v1.35.9/bin/linux/amd64/kubectl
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
curl -LO https://dl.k8s.io/release/v1.35.9/bin/linux/amd64/kubeadm
sudo install -m 0755 kubeadm /usr/local/bin/kubeadm
sudo kubeadm upgrade node

# [worker-node-01] upgrade kubelet and kubectl
curl -LO https://dl.k8s.io/release/v1.35.9/bin/linux/amd64/kubelet
curl -LO https://dl.k8s.io/release/v1.35.9/bin/linux/amd64/kubectl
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
curl -LO https://dl.k8s.io/release/v1.35.9/bin/linux/amd64/kubeadm
sudo install -m 0755 kubeadm /usr/local/bin/kubeadm
sudo kubeadm upgrade node

# [worker-node-02] upgrade kubelet and kubectl
curl -LO https://dl.k8s.io/release/v1.35.9/bin/linux/amd64/kubelet
curl -LO https://dl.k8s.io/release/v1.35.9/bin/linux/amd64/kubectl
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
