/** A pure transition: the next model and the effects for the composable to run. */
export type Update<Model, Msg, Effect> = (model: Model, msg: Msg) => readonly [Model, readonly Effect[]]

/** A message from an older query: its generation is not the model's. Messages without a generation are never stale. */
export function isStale(model: { readonly generation: number }, msg: object): boolean {
  return 'generation' in msg && msg.generation !== model.generation
}

export function assertNever(value: never): never {
  throw new Error(`Unhandled variant: ${JSON.stringify(value)}`)
}
