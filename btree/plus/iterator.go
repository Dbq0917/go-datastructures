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

const iteratorExhausted = -2

type iterator struct {
	node    *lnode
	index   int
	tree    *btree
	version uint64
	seek    Key
	key     Key
	started bool
}

func (iter *iterator) Next() bool {
	if iter.index == iteratorExhausted {
		return false
	}

	if iter.tree != nil && iter.version != iter.tree.version {
		iter.version = iter.tree.version
		var (
			node  *lnode
			index int
			found bool
		)
		if iter.started && iter.key != nil {
			node, index, found = iter.tree.firstAfter(iter.key)
		} else {
			node, index, found = iter.tree.firstAtOrAfter(iter.seek)
		}
		if !found {
			iter.node = nil
			iter.index = iteratorExhausted
			return false
		}

		iter.node = node
		iter.index = index - 1
		iter.started = false
	}

	iter.index++
	for iter.node != nil && iter.index >= len(iter.node.keys) {
		iter.node = iter.node.pointer
		iter.index = 0
	}
	if iter.node == nil {
		iter.index = iteratorExhausted
		return false
	}

	iter.key = iter.node.keys[iter.index]
	iter.started = true
	return true
}

func (iter *iterator) Value() Key {
	if iter.index == iteratorExhausted ||
		iter.node == nil ||
		iter.index < 0 || iter.index >= len(iter.node.keys) {

		return nil
	}

	return iter.node.keys[iter.index]
}

// exhaust is a test function that's not exported
func (iter *iterator) exhaust() keys {
	keys := make(keys, 0, 10)
	for iter := iter; iter.Next(); {
		keys = append(keys, iter.Value())
	}

	return keys
}

func nilIterator() *iterator {
	return &iterator{
		index: iteratorExhausted,
	}
}

func (tree *btree) firstAtOrAfter(key Key) (*lnode, int, bool) {
	return tree.findPosition(key, false)
}

func (tree *btree) firstAfter(key Key) (*lnode, int, bool) {
	return tree.findPosition(key, true)
}

func (tree *btree) findPosition(key Key, after bool) (*lnode, int, bool) {
	if tree.root == nil {
		return nil, 0, false
	}

	node := descendToLeaf(tree.root, key)
	for node != nil {
		i := keySearch(node.keys, key)
		if after && i < len(node.keys) && node.keys[i].Compare(key) == 0 {
			i++
		}
		if i < len(node.keys) {
			return node, i, true
		}
		node = node.pointer
	}

	return nil, 0, false
}

func descendToLeaf(n node, key Key) *lnode {
	switch n := n.(type) {
	case *lnode:
		return n
	case *inode:
		return descendToLeaf(n.nodes[n.childIndex(key)], key)
	default:
		return nil
	}
}
