import {
  ChannelConfig,
  ChannelEdge,
  ChannelNote,
  ChannelRuntime,
} from '@gruent/libs/legacy/engine/channels/channels'
import { ChannelNode } from '@gruent/libs/legacy/engine/nodes/v1'
import { create } from 'zustand'

/** The part of the editor that is saved with the channel. */
type Draft = Pick<State, 'steps' | 'edges' | 'notes' | 'runtime'>

type State = {
  steps: Map<string, ChannelNode>
  edges: Map<string, ChannelEdge>
  notes: Map<string, ChannelNote>
  channelName: string
  currentStep: ChannelNode | null
  currentEdge: ChannelEdge | null
  currentNote: ChannelNote | null
  runtime: ChannelRuntime
  validationErrors: {
    channelErrors: string[] | null
    stepErrors: Record<string, string[]> | null
  } | null
  status?: 'PUBLISHED' | 'UNPUBLISHED' | 'INITIALIZING'
  /** The saved version shown read-only on the canvas, or null while editing the draft. */
  viewedVersion: number | null
  /** The draft, including unsaved changes, set aside while a saved version is shown. */
  draft: Draft | null
}

type Action = {
  reset: () => void
  /** Shows a saved version instead of the draft. */
  viewVersion: (version: number, config: ChannelConfig) => void
  /** Returns to the draft that was open before a version was shown. */
  exitVersion: () => void
  /** Makes the shown version the draft. */
  adoptVersion: () => void
  upsertStep: (stepId: string, step: ChannelNode) => void
  moveStep: (stepId: string, coordinates: { x: number; y: number }) => void
  setStepConfig: (stepId: string, config: Record<string, unknown>) => void
  removeStep: (stepId: string) => void
  upsertEdge: (edgeId: string, edge: ChannelEdge) => void
  removeEdge: (edgeId: string) => void
  upsertNote: (noteId: string, note: ChannelNote) => void
  moveNote: (noteId: string, coordinates: { x: number; y: number }) => void
  removeNote: (noteId: string) => void
  setChannelName: (channelName: string) => void
  setCurrentStep: (currentStep: ChannelNode | null) => void
  setCurrentEdge: (edge: ChannelEdge | null) => void
  setCurrentNote: (note: ChannelNote | null) => void
  setRuntime: (runtime: ChannelRuntime) => void
  setValidationErrors: (
    validationErrors: {
      channelErrors: string[] | null
      stepErrors: Record<string, string[]> | null
    } | null,
  ) => void
  setStatus: (status: 'PUBLISHED' | 'UNPUBLISHED' | 'INITIALIZING') => void
}

const initialState: State = {
  steps: new Map([]),
  edges: new Map([]),
  notes: new Map([]),
  channelName: '',
  currentStep: null,
  currentEdge: null,
  currentNote: null,
  runtime: {
    size: 'small',
  },
  validationErrors: null,
  viewedVersion: null,
  draft: null,
}

const noSelection = { currentStep: null, currentEdge: null, currentNote: null }

const byId = <T extends { id: string }>(items?: T[] | null) =>
  new Map((items ?? []).map((item) => [item.id, item]))

const useChannelEditorStore = create<State & Action>((set, get) => ({
  ...initialState,
  reset: () => set(initialState),
  viewVersion: (version, config) => {
    const { draft, steps, edges, notes, runtime } = get()
    set({
      ...noSelection,
      steps: byId(config.nodes),
      edges: byId(config.edges),
      notes: byId(config.notes),
      runtime: config.runtime ?? initialState.runtime,
      validationErrors: null,
      viewedVersion: version,
      draft: draft ?? { steps, edges, notes, runtime },
    })
  },
  exitVersion: () => {
    const { draft } = get()
    if (!draft) return
    set({ ...noSelection, ...draft, validationErrors: null, viewedVersion: null, draft: null })
  },
  adoptVersion: () => set({ viewedVersion: null, draft: null }),
  upsertStep: (stepId, step) => {
    const steps = get().steps
    const updatedSteps = new Map(steps)
    updatedSteps.delete(stepId) // deleting plus setting causes the step to go to the top of the map, rendering on top in the editor
    updatedSteps.set(stepId, step)
    set({ steps: updatedSteps })
  },
  moveStep: (stepId, coordinates) => {
    const { steps, currentStep } = get()
    const step = steps.get(stepId)
    if (!step) return
    const updatedStep = { ...step, coordinates }
    const updatedSteps = new Map(steps)
    updatedSteps.set(stepId, updatedStep)
    // Keep the selected copy in sync so option panes don't write stale coordinates back
    set({
      steps: updatedSteps,
      ...(currentStep?.id === stepId ? { currentStep: updatedStep } : {}),
    })
  },
  setStepConfig: (stepId, config) => {
    const { steps, currentStep } = get()
    const step = steps.get(stepId)
    if (!step) return
    const updatedStep = {
      ...step,
      metadata: { ...step.metadata, config: config as ChannelNode['metadata']['config'] },
    }
    const updatedSteps = new Map(steps)
    updatedSteps.set(stepId, updatedStep)
    set({
      steps: updatedSteps,
      ...(currentStep?.id === stepId ? { currentStep: updatedStep } : {}),
    })
  },
  removeStep: (stepId) => {
    const { steps, edges } = get()
    const updatedSteps = new Map(steps)
    updatedSteps.delete(stepId)
    // Remove edges attached to the step so the channel config never references a missing step
    const updatedEdges = new Map(
      Array.from(edges).filter(
        ([_, edge]) => edge.from.nodeId !== stepId && edge.to.nodeId !== stepId,
      ),
    )
    set({ steps: updatedSteps, edges: updatedEdges })
  },
  upsertEdge: (edgeId, edge) => {
    const edges = get().edges
    const updatedEdges = new Map(edges)
    updatedEdges.delete(edgeId) // deleting plus setting causes the edge to go to the top of the map, rendering on top in the editor
    updatedEdges.set(edgeId, edge)
    set({ edges: updatedEdges })
  },
  removeEdge: (edgeId) => {
    const edges = get().edges
    const updatedEdges = new Map(edges)
    updatedEdges.delete(edgeId)
    set({ edges: updatedEdges })
  },
  upsertNote: (noteId, note) => {
    const notes = get().notes
    const updatedNotes = new Map(notes)
    updatedNotes.delete(noteId) // deleting plus setting causes the note to go to the top of the map, rendering on top in the editor
    updatedNotes.set(noteId, note)
    set({ notes: updatedNotes })
  },
  moveNote: (noteId, coordinates) => {
    const { notes, currentNote } = get()
    const note = notes.get(noteId)
    if (!note) return
    const updatedNote = { ...note, coordinates }
    const updatedNotes = new Map(notes)
    updatedNotes.set(noteId, updatedNote)
    set({
      notes: updatedNotes,
      ...(currentNote?.id === noteId ? { currentNote: updatedNote } : {}),
    })
  },
  removeNote: (noteId) => {
    const notes = get().notes
    const updatedNotes = new Map(notes)
    updatedNotes.delete(noteId)
    set({ notes: updatedNotes })
  },
  setChannelName: (channelName) => set({ channelName }),
  setCurrentStep: (currentStep) => set({ currentStep, currentEdge: null, currentNote: null }),
  setCurrentEdge: (currentEdge) => set({ currentStep: null, currentEdge, currentNote: null }),
  setCurrentNote: (currentNote) => set({ currentStep: null, currentEdge: null, currentNote }),
  setRuntime: (runtime) => set({ runtime }),
  setValidationErrors: (validationErrors) => set({ validationErrors }),
  setStatus: (status) => set({ status }),
}))

export default useChannelEditorStore
