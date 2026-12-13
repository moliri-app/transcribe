// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package ocr

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// A few steps through an ONNX file (protocol buffers, onnx.proto) without a protobuf library: the
// engine needs one tensor inside UVDoc's graph as its output (uvdocGridModel).

// pbField is one field of a protocol buffer message: its number, wire type and, for
// length-delimited fields, its bytes.
type pbField struct {
	num, wire int
	raw       []byte // the whole field as encoded, key included
	data      []byte // the payload of a length-delimited field
}

// pbFields splits a message into its fields.
func pbFields(b []byte) ([]pbField, error) {
	var fs []pbField
	for len(b) > 0 {
		start := b
		key, n := binary.Uvarint(b)
		if n <= 0 {
			return nil, errors.New("bad field key")
		}
		b = b[n:]
		f := pbField{num: int(key >> 3), wire: int(key & 7)}
		switch f.wire {
		case 0:
			_, n = binary.Uvarint(b)
			if n <= 0 {
				return nil, errors.New("bad varint")
			}
			b = b[n:]
		case 1:
			if len(b) < 8 {
				return nil, errors.New("short fixed64")
			}
			b = b[8:]
		case 5:
			if len(b) < 4 {
				return nil, errors.New("short fixed32")
			}
			b = b[4:]
		case 2:
			l, n := binary.Uvarint(b)
			if n <= 0 || uint64(len(b)-n) < l {
				return nil, errors.New("bad length")
			}
			f.data = b[n : n+int(l)]
			b = b[n+int(l):]
		default:
			return nil, fmt.Errorf("wire type %d", f.wire)
		}
		f.raw = start[:len(start)-len(b)]
		fs = append(fs, f)
	}
	return fs, nil
}

// pbBytes encodes a length-delimited field.
func pbBytes(num int, data []byte) []byte {
	out := binary.AppendUvarint(nil, uint64(num)<<3|2)
	out = binary.AppendUvarint(out, uint64(len(data)))
	return append(out, data...)
}

// pbVarint encodes a varint field.
func pbVarint(num int, v uint64) []byte {
	return binary.AppendUvarint(binary.AppendUvarint(nil, uint64(num)<<3), v)
}

// onnxNode is one node of a graph: its operator, inputs and outputs.
type onnxNode struct {
	op          string
	inputs, out []string
}

// Field numbers of onnx.proto.
const (
	onnxModelGraph  = 7  // ModelProto.graph
	onnxGraphNode   = 1  // GraphProto.node
	onnxGraphOutput = 12 // GraphProto.output
	onnxNodeInput   = 1  // NodeProto.input
	onnxNodeOutput  = 2  // NodeProto.output
	onnxNodeOp      = 4  // NodeProto.op_type
)

func onnxNodes(graph []pbField) ([]onnxNode, error) {
	var nodes []onnxNode
	for _, g := range graph {
		if g.num != onnxGraphNode || g.wire != 2 {
			continue
		}
		fs, err := pbFields(g.data)
		if err != nil {
			return nil, err
		}
		var n onnxNode
		for _, f := range fs {
			switch f.num {
			case onnxNodeInput:
				n.inputs = append(n.inputs, string(f.data))
			case onnxNodeOutput:
				n.out = append(n.out, string(f.data))
			case onnxNodeOp:
				n.op = string(f.data)
			}
		}
		nodes = append(nodes, n)
	}
	return nodes, nil
}

// uvdocGridModel rewrites UVDoc's ONNX model so that its only output is the grid it predicts
// (1×2×h×w, x and y of the source in −1…1 per point) instead of the image it samples with that
// grid: the engine samples the image itself and needs the grid to map the boxes back. The grid is
// the tensor that reaches GridSample's grid input through Identity, Transpose and Resize (UVDoc
// scales its coarse grid up to the image's size).
func uvdocGridModel(model []byte) ([]byte, error) {
	top, err := pbFields(model)
	if err != nil {
		return nil, err
	}
	gi := -1
	for i, f := range top {
		if f.num == onnxModelGraph && f.wire == 2 {
			gi = i
		}
	}
	if gi < 0 {
		return nil, errors.New("no graph")
	}
	graph, err := pbFields(top[gi].data)
	if err != nil {
		return nil, err
	}
	nodes, err := onnxNodes(graph)
	if err != nil {
		return nil, err
	}
	producer := map[string]onnxNode{}
	for _, n := range nodes {
		for _, o := range n.out {
			producer[o] = n
		}
	}
	grid := ""
	for _, n := range nodes {
		if n.op == "GridSample" && len(n.inputs) == 2 {
			grid = n.inputs[1]
		}
	}
	if grid == "" {
		return nil, errors.New("no GridSample")
	}
	for range 16 {
		n, ok := producer[grid]
		if !ok || len(n.inputs) == 0 || (n.op != "Identity" && n.op != "Transpose" && n.op != "Resize" && n.op != "Cast") {
			break
		}
		grid = n.inputs[0]
	}
	if _, ok := producer[grid]; !ok {
		return nil, errors.New("grid tensor not found")
	}
	// ValueInfoProto{name, type: TypeProto{tensor_type: {elem_type: FLOAT}}}
	out := append(pbBytes(1, []byte(grid)), pbBytes(2, pbBytes(1, pbVarint(1, 1)))...)
	var g []byte
	for _, f := range graph {
		if f.num == onnxGraphOutput {
			continue
		}
		g = append(g, f.raw...)
	}
	g = append(g, pbBytes(onnxGraphOutput, out)...)
	var m []byte
	for i, f := range top {
		if i == gi {
			m = append(m, pbBytes(onnxModelGraph, g)...)
			continue
		}
		m = append(m, f.raw...)
	}
	return m, nil
}
