'use client';

import React, { useState } from 'react';
import { RaftClusterSimulator } from './RaftClusterSimulator';
import { ShardMigrationSimulator } from './ShardMigrationSimulator';
import { ProtocolScenarioSimulator } from './ProtocolScenarioSimulator';

interface Props {
  simulatorId?: string;
  simulatorPreset?: string;
}

export function SimulatorHub({ simulatorId, simulatorPreset }: Props) {
  const defaultMode =
    simulatorId === 'raft'
      ? 'raft'
      : simulatorId === 'sharding'
      ? 'sharding'
      : 'scenario';

  const [overrideMode, setOverrideMode] = useState<'lesson' | 'raft' | 'sharding'>('lesson');

  const activeMode = overrideMode === 'lesson' ? defaultMode : overrideMode;
  const scenarioPreset =
    simulatorPreset === 'raft-scheduler'
      ? 'mapreduce'
      : simulatorPreset === 'sharded-kv'
      ? 'rpc-dedup'
      : simulatorPreset;

  return (
    <div className="space-y-4">
      {/* Switcher bar letting learners jump between Lesson Simulator, Full Raft Sim, & Shard Ring Sim */}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-ps-border bg-ps-panel/60 px-3.5 py-2 text-xs">
        <span className="text-slate-300">
          Deterministic Protocol Simulator — step forward/backward through virtual clock ticks & inject faults.
        </span>
        <div className="flex items-center gap-1.5">
          <button
            onClick={() => setOverrideMode('lesson')}
            className={`rounded px-2.5 py-1 font-medium ${
              overrideMode === 'lesson'
                ? 'bg-ps-accent text-white'
                : 'bg-ps-surface text-slate-300 hover:text-white'
            }`}
          >
            Lesson Default
          </button>
          <button
            onClick={() => setOverrideMode('raft')}
            className={`rounded px-2.5 py-1 font-medium ${
              overrideMode === 'raft'
                ? 'bg-ps-accent text-white'
                : 'bg-ps-surface text-slate-300 hover:text-white'
            }`}
          >
            Raft Cluster & Lamport Sim
          </button>
          <button
            onClick={() => setOverrideMode('sharding')}
            className={`rounded px-2.5 py-1 font-medium ${
              overrideMode === 'sharding'
                ? 'bg-ps-accent text-white'
                : 'bg-ps-surface text-slate-300 hover:text-white'
            }`}
          >
            Consistent Hash & Shard Migration Sim
          </button>
        </div>
      </div>

      {activeMode === 'raft' && <RaftClusterSimulator preset={simulatorPreset} />}
      {activeMode === 'sharding' && <ShardMigrationSimulator preset={simulatorPreset} />}
      {activeMode === 'scenario' && (
        <ProtocolScenarioSimulator preset={scenarioPreset} />
      )}
    </div>
  );
}
