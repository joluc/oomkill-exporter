// Copyright 2024 SAP SE
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package exporter

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/euank/go-kmsg-parser/v2/kmsgparser"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"
)

func TestGetContainerIDFromLog(t *testing.T) {
	klog, podUIDs, containerIDs := getTestData()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	// Compile the default pattern
	pattern := regexp.MustCompile(defaultPattern)

	exp := &Exporter{
		logger:  logger,
		kmesgRE: pattern,
	}

	var extractedContainerIDs []string
	var extractedPodUIDs []string

	for _, msg := range klog {
		parsedMsg, err := parseMessage(msg)
		require.NoError(t, err, "There should be no error while parsing kernel log")
		uid, cid := exp.getContainerIDFromLog(parsedMsg.Message)
		extractedContainerIDs = append(extractedContainerIDs, cid)
		extractedPodUIDs = append(extractedPodUIDs, uid)
	}

	require.Equal(t, containerIDs, extractedContainerIDs, "Extracted container ids do not match the expected result")
	require.Equal(t, podUIDs, extractedPodUIDs, "Extracted pod UIDs do not match the expected result")
}

func parseMessage(input string) (kmsgparser.Message, error) {
	// Format:
	//   PRIORITY,SEQUENCE_NUM,TIMESTAMP,-;MESSAGE
	parts := strings.SplitN(input, ";", 2)
	if len(parts) != 2 {
		return kmsgparser.Message{}, errors.New("invalid kmsg; must contain a ';'")
	}

	metadata, message := parts[0], parts[1]

	metadataParts := strings.Split(metadata, ",")
	if len(metadataParts) < 3 {
		return kmsgparser.Message{}, errors.New("invalid kmsg: must contain at least 3 ',' separated pieces at the start")
	}

	return kmsgparser.Message{
		Message: message,
	}, nil
}

func getTestData() (klog, podUIDs, containerIDs []string) {
	klog = []string{
		"6,22743,6115623303887,-;oom-kill:constraint=CONSTRAINT_MEMCG,nodemask=(null),cpuset=9f02d9fa0049eb2655fc83c765f142362b2cb403b57b70ba3185071015ca3b64,mems_allowed=0-1,oom_memcg=/kubepods/burstable/podd11ab7b0-d6db-4a24-a7de-4a2faf1e6980/9f02d9fa0049eb2655fc83c765f142362b2cb403b57b70ba3185071015ca3b64,task_memcg=/kubepods/burstable/podd11ab7b0-d6db-4a24-a7de-4a2faf1e6980/9f02d9fa0049eb2655fc83c765f142362b2cb403b57b70ba3185071015ca3b64,task=prometheus-conf,pid=3401999,uid=0",
		"6,23800,6780904484233,-;oom-kill:constraint=CONSTRAINT_MEMCG,nodemask=(null),cpuset=cri-containerd-2260b35b008a15bd118e629c0c5d74e7f3a1fe18c724fbac61a54862fea196dc.scope,mems_allowed=0,oom_memcg=/kubepods.slice/kubepods-burstable.slice/kubepods-burstable-poddfc377c9_c533_4d51_af9e_6e0e0b3db83b.slice,task_memcg=/kubepods.slice/kubepods-burstable.slice/kubepods-burstable-poddfc377c9_c533_4d51_af9e_6e0e0b3db83b.slice/cri-containerd-2260b35b008a15bd118e629c0c5d74e7f3a1fe18c724fbac61a54862fea196dc.scope,task=stress,pid=255629,uid=0",
	}
	// Captured on k3s v1.34, systemd cgroup driver: Guaranteed pod (no QoS slice).
	klog = append(klog,
		"6,24001,1030278260659,-;oom-kill:constraint=CONSTRAINT_MEMCG,nodemask=(null),cpuset=cri-containerd-66d12029e5a31e5e276301e1230b6944a1391a7e012a1101824d243bae6891db.scope,mems_allowed=0,oom_memcg=/kubepods.slice/kubepods-pod4aa809b5_dc4c_4b80_a03c_2ac3f443aa43.slice,task_memcg=/kubepods.slice/kubepods-pod4aa809b5_dc4c_4b80_a03c_2ac3f443aa43.slice/cri-containerd-66d12029e5a31e5e276301e1230b6944a1391a7e012a1101824d243bae6891db.scope,task=tail,pid=956273,uid=0",
		// systemd BestEffort
		"6,24002,1030278260700,-;oom-kill:constraint=CONSTRAINT_MEMCG,nodemask=(null),cpuset=cri-containerd-aa00000000000000000000000000000000000000000000000000000000000001.scope,mems_allowed=0,oom_memcg=/kubepods.slice/kubepods-besteffort.slice/kubepods-besteffort-pod0a1b2c3d_0000_1111_2222_333344445555.slice,task_memcg=/kubepods.slice/kubepods-besteffort.slice/kubepods-besteffort-pod0a1b2c3d_0000_1111_2222_333344445555.slice/cri-containerd-aa00000000000000000000000000000000000000000000000000000000000001.scope,task=x,pid=1,uid=0",
		// cgroupfs Guaranteed
		"6,24003,1030278260800,-;oom-kill:constraint=CONSTRAINT_MEMCG,nodemask=(null),cpuset=bb00000000000000000000000000000000000000000000000000000000000002,mems_allowed=0,oom_memcg=/kubepods/pod0a1b2c3d-0000-1111-2222-333344445556/bb00000000000000000000000000000000000000000000000000000000000002,task_memcg=/kubepods/pod0a1b2c3d-0000-1111-2222-333344445556/bb00000000000000000000000000000000000000000000000000000000000002,task=x,pid=1,uid=0",
		// cgroupfs BestEffort
		"6,24004,1030278260900,-;oom-kill:constraint=CONSTRAINT_MEMCG,nodemask=(null),cpuset=cc00000000000000000000000000000000000000000000000000000000000003,mems_allowed=0,oom_memcg=/kubepods/besteffort/pod0a1b2c3d-0000-1111-2222-333344445557/cc00000000000000000000000000000000000000000000000000000000000003,task_memcg=/kubepods/besteffort/pod0a1b2c3d-0000-1111-2222-333344445557/cc00000000000000000000000000000000000000000000000000000000000003,task=x,pid=1,uid=0",
	)
	podUIDs = []string{
		"d11ab7b0-d6db-4a24-a7de-4a2faf1e6980",
		"dfc377c9_c533_4d51_af9e_6e0e0b3db83b",
		"4aa809b5_dc4c_4b80_a03c_2ac3f443aa43",
		"0a1b2c3d_0000_1111_2222_333344445555",
		"0a1b2c3d-0000-1111-2222-333344445556",
		"0a1b2c3d-0000-1111-2222-333344445557",
	}
	containerIDs = []string{
		"9f02d9fa0049eb2655fc83c765f142362b2cb403b57b70ba3185071015ca3b64",
		"2260b35b008a15bd118e629c0c5d74e7f3a1fe18c724fbac61a54862fea196dc",
		"66d12029e5a31e5e276301e1230b6944a1391a7e012a1101824d243bae6891db",
		"aa00000000000000000000000000000000000000000000000000000000000001",
		"bb00000000000000000000000000000000000000000000000000000000000002",
		"cc00000000000000000000000000000000000000000000000000000000000003",
	}
	return
}

func newTestExporter(t *testing.T, lookup func(string) (map[string]string, error)) *Exporter {
	t.Helper()
	var labels []string
	for _, label := range prometheusContainerLabels {
		labels = append(labels, label)
	}
	return &Exporter{
		logger:               slog.New(slog.NewTextHandler(io.Discard, nil)),
		kmesgRE:              regexp.MustCompile(defaultPattern),
		kubernetesCounterVec: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "klog_pod_oomkill"}, labels),
		unmatchedCounter:     prometheus.NewCounter(prometheus.CounterOpts{Name: "klog_oomkill_unmatched_total"}),
		lookupLabels:         lookup,
	}
}

func TestProcessLogMessageCountsUnmatchedOOMLines(t *testing.T) {
	exp := newTestExporter(t, func(string) (map[string]string, error) { return nil, errors.New("unused") })

	exp.processLogMessage("oom-kill:constraint=CONSTRAINT_MEMCG,nodemask=(null),task_memcg=/system.slice/foo.service,task=foo,pid=1,uid=0")
	exp.processLogMessage("Memory cgroup out of memory: Killed process 1 (foo)")

	require.Equal(t, 1.0, testutil.ToFloat64(exp.unmatchedCounter), "only the oom-kill line counts as unmatched")
	require.Equal(t, 0, testutil.CollectAndCount(exp.kubernetesCounterVec))
}

func TestProcessLogMessageCountsWhenContainerLookupFails(t *testing.T) {
	exp := newTestExporter(t, func(string) (map[string]string, error) { return nil, errors.New("not found") })
	klog, _, _ := getTestData()
	msg, err := parseMessage(klog[2])
	require.NoError(t, err)

	exp.processLogMessage(msg.Message)

	c, err := exp.kubernetesCounterVec.GetMetricWith(prometheus.Labels{
		"container_name": "", "namespace": "", "pod_name": "", "pod_uid": "4aa809b5-dc4c-4b80-a03c-2ac3f443aa43",
	})
	require.NoError(t, err)
	require.Equal(t, 1.0, testutil.ToFloat64(c))
}

func TestProcessLogMessageUsesContainerLabels(t *testing.T) {
	exp := newTestExporter(t, func(string) (map[string]string, error) {
		return map[string]string{
			"io.kubernetes.container.name": "hog",
			"io.kubernetes.pod.namespace":  "oom-test",
			"io.kubernetes.pod.uid":        "4aa809b5-dc4c-4b80-a03c-2ac3f443aa43",
			"io.kubernetes.pod.name":       "oom-guaranteed",
		}, nil
	})
	klog, _, _ := getTestData()
	msg, err := parseMessage(klog[2])
	require.NoError(t, err)

	exp.processLogMessage(msg.Message)

	c, err := exp.kubernetesCounterVec.GetMetricWith(prometheus.Labels{
		"container_name": "hog", "namespace": "oom-test", "pod_name": "oom-guaranteed", "pod_uid": "4aa809b5-dc4c-4b80-a03c-2ac3f443aa43",
	})
	require.NoError(t, err)
	require.Equal(t, 1.0, testutil.ToFloat64(c))
	require.Equal(t, 0.0, testutil.ToFloat64(exp.unmatchedCounter))
}
