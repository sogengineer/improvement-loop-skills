/** 動いている段が無いときは光を0にする（何かが動いていれば光はちょうど1つ） */
export function lightCount(running: boolean): number {
  return running ? 1 : 0;
}
