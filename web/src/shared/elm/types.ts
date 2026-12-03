/** A pure transition: the next model and the effects for the composable to run. */
export type Update<Model, Msg, Effect> = (model: Model, msg: Msg) => readonly [Model, readonly Effect[]]

export function assertNever(value: never): never {
  throw new Error(`Unhandled variant: ${JSON.stringify(value)}`)
}
