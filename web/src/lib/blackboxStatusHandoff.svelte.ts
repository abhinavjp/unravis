let savedRedis = $state('');

export const recorderHandoff = {
  get savedRedis() { return savedRedis; },
  set savedRedis(id: string) { savedRedis = id; }
};
