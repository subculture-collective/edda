export type ClericEquipment = 'a' | 'b';

// Matches srd521.SupportedBuild.ChooseEquipment: Acolyte's items and 8 GP stay
// with either class package, and the server grants only what it holds.
export const clericEquipment: Record<ClericEquipment, { readonly label: string; readonly summary: string; readonly armorClass: number }> = {
  a: { label: 'Package A: Chain Shirt, Shield, Mace, Holy Symbol, Priest’s Pack and 7 GP', summary: 'chain shirt and shield worn, mace carried, a second Holy Symbol, Priest’s Pack, 15 GP', armorClass: 16 },
  b: { label: 'Package B: 110 GP', summary: '118 GP · unarmored', armorClass: 11 },
};
