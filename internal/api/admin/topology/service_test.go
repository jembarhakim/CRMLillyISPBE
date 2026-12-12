package topology

import (
	"testing"

	"skripsi-be/internal/models/entities"
)

func TestCapacityStateColors(t *testing.T) {
	green := entities.TopologyNode{TotalPorts: 16, UsedPorts: 4, DamagedPorts: 0}
	if green.CapacityState() != "green" || green.AvailablePorts() != 12 {
		t.Fatalf("expected green/12, got %s/%d", green.CapacityState(), green.AvailablePorts())
	}

	yellow := entities.TopologyNode{TotalPorts: 8, UsedPorts: 6, DamagedPorts: 0}
	if yellow.CapacityState() != "yellow" || yellow.AvailablePorts() != 2 {
		t.Fatalf("expected yellow/2, got %s/%d", yellow.CapacityState(), yellow.AvailablePorts())
	}

	red := entities.TopologyNode{TotalPorts: 8, UsedPorts: 7, DamagedPorts: 1}
	if red.CapacityState() != "red" || red.AvailablePorts() != 0 {
		t.Fatalf("expected red/0, got %s/%d", red.CapacityState(), red.AvailablePorts())
	}
}

func TestBuildTreeHierarchy(t *testing.T) {
	p1 := "olt-1"
	p2 := "odc-1"
	nodes := []entities.TopologyNode{
		{ID: "olt-1", NodeType: "olt", Name: "OLT-Main", Code: "OLT-01"},
		{ID: "odc-1", ParentID: &p1, NodeType: "odc", Name: "ODC-North", Code: "ODC-01"},
		{ID: "odp-1", ParentID: &p2, NodeType: "odp", Name: "ODP-01", Code: "ODP-01", TotalPorts: 8, UsedPorts: 6},
	}
	tree := BuildTree(nodes, map[string]int64{"odp-1": 6})
	if len(tree) != 1 || tree[0].ID != "olt-1" {
		t.Fatalf("expected 1 root OLT node, got %+v", tree)
	}
	if len(tree[0].Children) != 1 || len(tree[0].Children[0].Children) != 1 {
		t.Fatalf("expected nested OLT -> ODC -> ODP chain, got %+v", tree[0].Children)
	}
	odp := tree[0].Children[0].Children[0]
	if odp.AvailablePorts != 2 || !odp.SalesAlert || odp.CapacityColor != "yellow" {
		t.Fatalf("unexpected ODP DTO: %+v", odp)
	}
}
