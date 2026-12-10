import { setup } from './harness.mjs';

const fixture = setup(process.argv[2]);
let reads = 0;
await fixture.pass({
  getRequests: async () => {
    const entries = await fixture.store.listRequests();
    if (++reads === 3) {
      process.send({ event: 'between', requests: entries.length });
      return new Promise(() => {});
    }
    return entries;
  },
});
