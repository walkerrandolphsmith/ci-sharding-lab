RSpec.describe DiscountRules do
  it "gives a base discount on large orders" do
    expect(described_class.percent_off(subtotal_cents: 12_000, loyalty_years: 0)).to eq(10)
  end

  it "caps the discount" do
    expect(described_class.percent_off(subtotal_cents: 12_000, loyalty_years: 20)).to eq(25)
  end
end
