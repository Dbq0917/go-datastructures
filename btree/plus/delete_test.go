/*
Copyright 2014 Workiva, LLC

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

 http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package plus

import (
	"fmt"
	"math/rand"
	"sort"
	"testing"
)

func TestPlusDeleteFromSingleLeaf(t *testing.T) {
	tree := newBTree(64)
	tree.Insert(
		newMockKey(0),
		newMockKey(1),
		newMockKey(2),
		newMockKey(3),
		newMockKey(4),
	)

	deleted := tree.Delete(newMockKey(2), newMockKey(3), newMockKey(99))
	if len(deleted) != 2 || plusDeleteMockValue(deleted[0]) != 2 || plusDeleteMockValue(deleted[1]) != 3 {
		t.Fatalf("unexpected deleted keys: %#v", deleted)
	}

	if tree.Len() != 3 {
		t.Fatalf("expected len 3, got %d", tree.Len())
	}
	if tree.Get(newMockKey(2))[0] != nil {
		t.Fatal("expected deleted key to be absent")
	}

	plusDeleteAssertIteratedValues(t, tree, newMockKey(2), []int{4})
	validatePlusDeleteTree(t, tree, []int{0, 1, 4})
}

func TestPlusDeleteCollapsesEmptyRoot(t *testing.T) {
	tree := newBTree(3)
	values := make([]int, 0, 200)
	for i := 0; i < 200; i++ {
		tree.Insert(newMockKey(i))
		values = append(values, i)
	}

	tree.Delete(constructMockKeys(100)...)
	validatePlusDeleteTree(t, tree, values[100:])

	tree.Delete(constructMockKeys(200)...)
	if tree.Len() != 0 {
		t.Fatalf("expected empty tree, got len %d", tree.Len())
	}
	validatePlusDeleteTree(t, tree, nil)

	iter := tree.Iter(newMockKey(0))
	if iter.Next() {
		t.Fatalf("expected empty iterator, got %d", plusDeleteMockValue(iter.Value()))
	}

	tree.Insert(newMockKey(42))
	validatePlusDeleteTree(t, tree, []int{42})
}

func TestPlusDeleteRandomized(t *testing.T) {
	for _, nodeSize := range []uint64{3, 4, 5, 8, 16} {
		for seed := int64(0); seed < 5; seed++ {
			t.Run(fmt.Sprintf("size-%d-seed-%d", nodeSize, seed), func(t *testing.T) {
				random := rand.New(rand.NewSource(seed))
				tree := newBTree(nodeSize)
				present := make(map[int]bool)

				for _, value := range random.Perm(400) {
					tree.Insert(newMockKey(value))
					present[value] = true
				}
				validatePlusDeleteTree(t, tree, plusDeleteSortedIntKeys(present))

				deletes := random.Perm(400)
				for i, value := range deletes {
					tree.Delete(newMockKey(value))
					delete(present, value)

					if random.Intn(5) == 0 || i == len(deletes)-1 {
						validatePlusDeleteTree(t, tree, plusDeleteSortedIntKeys(present))
					}
				}

				for value := 400; value < 500; value++ {
					tree.Insert(newMockKey(value))
					present[value] = true
				}
				validatePlusDeleteTree(t, tree, plusDeleteSortedIntKeys(present))

				for _, value := range random.Perm(100) {
					tree.Delete(newMockKey(value + 400))
					delete(present, value+400)
				}
				validatePlusDeleteTree(t, tree, plusDeleteSortedIntKeys(present))
			})
		}
	}
}

func TestPlusDeleteIteratorContinues(t *testing.T) {
	tree := newBTree(4)
	for i := 0; i < 40; i++ {
		tree.Insert(newMockKey(i))
	}

	iter := tree.Iter(newMockKey(10)).(*iterator)
	if !iter.Next() || plusDeleteMockValue(iter.Value()) != 10 {
		t.Fatal("expected iterator to start at 10")
	}

	tree.Delete(constructMockKeys(30)...)
	var got []int
	for iter.Next() {
		got = append(got, plusDeleteMockValue(iter.Value()))
	}

	expected := []int{30, 31, 32, 33, 34, 35, 36, 37, 38, 39}
	if !plusDeleteEqualInts(got, expected) {
		t.Fatalf("expected %v, got %v", expected, got)
	}
}

func TestPlusDeleteIteratorStartsAfterDelete(t *testing.T) {
	tree := newBTree(4)
	for i := 0; i < 20; i++ {
		tree.Insert(newMockKey(i))
	}

	iter := tree.Iter(newMockKey(4)).(*iterator)
	tree.Delete(constructMockKeys(8)...)
	plusDeleteAssertIteratedValuesFrom(t, iter, []int{8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19})
}

func TestPlusDeleteWhileIterating(t *testing.T) {
	tree := newBTree(4)
	for i := 0; i < 40; i++ {
		tree.Insert(newMockKey(i))
	}

	var got []int
	for iter := tree.Iter(newMockKey(0)); iter.Next(); {
		value := plusDeleteMockValue(iter.Value())
		got = append(got, value)
		tree.Delete(newMockKey(value))
	}

	expected := make([]int, 40)
	for i := range expected {
		expected[i] = i
	}
	if !plusDeleteEqualInts(got, expected) {
		t.Fatalf("expected %v, got %v", expected, got)
	}
	if tree.Len() != 0 {
		t.Fatalf("expected empty tree, got len %d", tree.Len())
	}
	validatePlusDeleteTree(t, tree, nil)
}

func plusDeleteAssertIteratedValues(t *testing.T, tree *btree, start Key, expected []int) {
	t.Helper()
	plusDeleteAssertIteratedValuesFrom(t, tree.Iter(start), expected)
}

func plusDeleteAssertIteratedValuesFrom(t *testing.T, iter Iterator, expected []int) {
	t.Helper()
	var got []int
	for iter.Next() {
		got = append(got, plusDeleteMockValue(iter.Value()))
	}
	if !plusDeleteEqualInts(got, expected) {
		t.Fatalf("expected %v, got %v", expected, got)
	}
}

func validatePlusDeleteTree(t *testing.T, tree *btree, expected []int) {
	t.Helper()
	if tree.Len() != uint64(len(expected)) {
		t.Fatalf("expected len %d, got %d", len(expected), tree.Len())
	}

	leaves, _ := walkPlusDeleteTree(t, tree, tree.root, true)
	for i, leaf := range leaves {
		next := (*lnode)(nil)
		if i < len(leaves)-1 {
			next = leaves[i+1]
		}
		if leaf.pointer != next {
			t.Fatalf("leaf %d points to %p, expected %p", i, leaf.pointer, next)
		}
	}

	var got []int
	for _, leaf := range leaves {
		for _, key := range leaf.keys {
			got = append(got, plusDeleteMockValue(key))
		}
	}
	if !plusDeleteEqualInts(got, expected) {
		t.Fatalf("expected keys %v, got %v", expected, got)
	}
}

func walkPlusDeleteTree(t *testing.T, tree *btree, n node, root bool) ([]*lnode, int) {
	t.Helper()
	switch n := n.(type) {
	case *lnode:
		if !root && uint64(len(n.keys)) < tree.minLeafKeys() {
			t.Fatalf("leaf underflow: %d keys", len(n.keys))
		}
		for i := 1; i < len(n.keys); i++ {
			if n.keys[i-1].Compare(n.keys[i]) < 0 {
				t.Fatalf("leaf keys are not sorted at %d: %#v %#v", i, n.keys[i-1], n.keys[i])
			}
		}
		return []*lnode{n}, 0
	case *inode:
		if !root && uint64(len(n.keys)) < tree.minInternalKeys() {
			t.Fatalf("internal underflow: %d keys", len(n.keys))
		}
		if len(n.nodes) != len(n.keys)+1 {
			t.Fatalf("internal node has %d keys and %d children", len(n.keys), len(n.nodes))
		}

		var leaves []*lnode
		height := -1
		for i, key := range n.keys {
			if !sameTreeKey(key, subtreeFirstKey(n.nodes[i+1])) {
				t.Fatalf(
					"separator %d is %d, child first is %d; keys=%v child firsts=%v",
					i,
					plusDeleteMockValue(key),
					plusDeleteMockValue(subtreeFirstKey(n.nodes[i+1])),
					plusDeleteValuesOf(n.keys),
					plusDeleteFirstValues(n.nodes),
				)
			}
		}
		for _, child := range n.nodes {
			childLeaves, childHeight := walkPlusDeleteTree(t, tree, child, false)
			if height == -1 {
				height = childHeight
			} else if height != childHeight {
				t.Fatalf("unbalanced children: heights %d and %d", height, childHeight)
			}
			leaves = append(leaves, childLeaves...)
		}
		return leaves, height + 1
	default:
		t.Fatalf("unknown node type %T", n)
		return nil, 0
	}
}

func plusDeleteSortedIntKeys(values map[int]bool) []int {
	result := make([]int, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Ints(result)
	return result
}

func plusDeleteEqualInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func plusDeleteMockValue(key Key) int {
	return key.(*mockKey).value
}

func plusDeleteValuesOf(keys keys) []int {
	values := make([]int, len(keys))
	for i, key := range keys {
		values[i] = plusDeleteMockValue(key)
	}
	return values
}

func plusDeleteFirstValues(nodes nodes) []int {
	values := make([]int, len(nodes))
	for i, node := range nodes {
		values[i] = plusDeleteMockValue(subtreeFirstKey(node))
	}
	return values
}
