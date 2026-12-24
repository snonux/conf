package rnodes

import (
	. "git.buetow.org/gonf/api"

	"git.buetow.org/conf/gonf/paths"
)

// NodePortGuard stages the pod-source guard independently of Kubernetes rules.
type NodePortGuard struct{ RequiresRoot }

// OptsStage keeps staging out of ordinary parallel r-node deployments.
func (NodePortGuard) OptsStage() TaskOptions {
	return TaskOptions{Operational()}
}

// Stage installs the NodePort candidate and guarded tools without loading rules.
func (NodePortGuard) Stage() {
	const assets = "nodeport-guard/"
	EnsureDir("/etc/f3s-nodeport-guard", RootPrivate)
	InstallFile("/etc/f3s-nodeport-guard/candidate.nft",
		paths.RNodeAsset(assets+"f3s-nodeport-guard.nft"), RootPrivate,
		WithValidation("/usr/sbin/nft", List("-c", "-f", CandidatePath)))
	Script("/usr/local/sbin/f3s-nodeport-guard", paths.RNodeAsset(assets+"f3s-nodeport-guard"))
	SystemdUnits(UnitFile(paths.RNodeAsset(assets + "f3s-nodeport-guard.service")))
}
