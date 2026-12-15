#![allow(incomplete_features)]
#![feature(adt_const_params, unsized_const_params)]

pub use rocksalt::*;

// Lacking:
//
// - Error is a lacking as its just a basic enum, maybe use errorcode.
// - Client generation incomplete.

// We need a few Solana things in scope in order to properly abstract Solana.
use solana_program::{
    account_info::AccountInfo,
    pubkey::Pubkey,
    program_error::ProgramError,
    rent::Rent,
    sysvar::SysvarId,
};

use std::slice::Iter;

pub use borsh::{
    BorshDeserialize,
    BorshSerialize,
};

/// Sysvar read from its account, as `solana_program::sysvar::Sysvar::from_account_info` did before 3.0.
pub trait SolanaSysvar: SysvarId + serde::de::DeserializeOwned {
    fn from_account_info(account_info: &AccountInfo) -> std::result::Result<Self, ProgramError> {
        if !Self::check_id(account_info.key) {
            return Err(ProgramError::InvalidArgument);
        }
        bincode::deserialize(&account_info.data.borrow()).map_err(|_| ProgramError::InvalidArgument)
    }
}

impl<Var: SysvarId + serde::de::DeserializeOwned> SolanaSysvar for Var {}

// Expose all submodules for consumption.
pub mod error;
pub mod event_cpi;
pub mod macros;
pub mod processors;
pub mod types;

// We can also re-export a set of types at module scope, this defines the intended API we expect
// people to be able to use from top-level.
pub use crate::{
    error::{
        ErrBox,
        Result,
        SolitaireError,
    },
    event_cpi::emit_event_cpi,
    macros::*,
    processors::{
        keyed::Keyed,
        peel::Peel,
        persist::Persist,
        seeded::{
            invoke_seeded,
            AccountOwner,
            AccountSize,
            Creatable,
            Owned,
            Seeded,
        },
    },
    types::*,
};

/// Library name and version to print in entrypoint. Must be evaluated in this crate in order to do the right thing
pub const PKG_NAME_VERSION: &str = concat!(env!("CARGO_PKG_NAME"), " ", env!("CARGO_PKG_VERSION"));

// Anchor-compatible discriminator: SHA256("anchor:event")[..8]
pub const EVENT_IX_TAG: u64 = 0x1d9acb512ea545e4;
pub const EVENT_IX_TAG_LE: [u8; 8] = EVENT_IX_TAG.to_le_bytes();

/// Seed for the Anchor event authority PDA.
pub const EVENT_AUTHORITY_SEED: &[u8] = b"__event_authority";

pub struct ExecutionContext<'a, 'b: 'a> {
    /// A reference to the program_id of the current program.
    pub program_id: &'a Pubkey,

    /// All accounts passed into the program
    pub accounts: &'a [AccountInfo<'b>],
}

/// Lamports to pay to an account being created
pub enum CreationLamports {
    Exempt,
    Amount(u64),
}

impl CreationLamports {
    /// Amount of lamports to be paid in account creation
    pub fn amount(self, size: usize) -> Result<u64> {
        match self {
            // Rent::get() is used over Rent::default() here in case on-chain Rent has diverged from
            // the Solana defaults. Unlike `default()`, the `get()` call only works on-chain and in
            // Solana's test framework, it will fail in unit tests. In those environments one can use
            // the following:
            // `CreationLamports::Amount(Rent::default().minimum_balance(size))`
            CreationLamports::Exempt => Ok(<Rent as solana_program::sysvar::Sysvar>::get()?.minimum_balance(size)),
            CreationLamports::Amount(v) => Ok(v),
        }
    }
}

/// Trait definition that describes types that can be constructed from a list of solana account
/// references. A list of dependent accounts is produced as a side effect of the parsing stage.
pub trait FromAccounts<'a, 'b: 'a> {
    fn from<T>(_: &'a Pubkey, _: &mut Iter<'a, AccountInfo<'b>>, _: &'a T) -> Result<Box<Self>>
    where
        Self: Sized;
}
