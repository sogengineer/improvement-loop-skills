const files = import.meta.glob("../../src/*.tsx", { eager: true });
Object.keys(files);
